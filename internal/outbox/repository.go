package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrDeadLetterNotFound = errors.New("dead letter event not found")

type Event struct {
	ID            int64
	EventID       string
	TenantID      string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       json.RawMessage
	Status        string
	Attempts      int
	MaxAttempts   int
	LastError     string
	NextAttemptAt time.Time
	CreatedAt     time.Time
}

type Repository struct {
	db *pgxpool.Pool
}

func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{db: db}
}

// InsertTx inserta el evento dentro de la misma transacción que decision_audit.
func (r *Repository) InsertTx(ctx context.Context, tx pgx.Tx, evt Event) error {
	const q = `
		INSERT INTO outbox_events (
			event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload
		) VALUES ($1, $2, $3, $4, $5, $6)
		ON CONFLICT (event_id) DO NOTHING
	`
	_, err := tx.Exec(ctx, q,
		evt.EventID,
		evt.TenantID,
		evt.AggregateType,
		evt.AggregateID,
		evt.EventType,
		evt.Payload,
	)
	return err
}

// ClaimPendingBatch reclama un lote de eventos listos para procesar sin bloquear otros workers.
func (r *Repository) ClaimPendingBatch(ctx context.Context, limit int) ([]Event, error) {
	const q = `
		WITH cte AS (
			SELECT id
			FROM outbox_events
			WHERE status = 'PENDING'
			  AND next_attempt_at <= NOW()
			ORDER BY next_attempt_at ASC, id ASC
			FOR UPDATE SKIP LOCKED
			LIMIT $1
		)
		UPDATE outbox_events o
		SET status = 'PROCESSING',
		    updated_at = NOW()
		FROM cte
		WHERE o.id = cte.id
		RETURNING o.id, o.event_id, o.tenant_id, o.aggregate_type, o.aggregate_id,
		          o.event_type, o.payload, o.attempts, o.max_attempts
	`
	rows, err := r.db.Query(ctx, q, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var events []Event
	for rows.Next() {
		var e Event
		if err := rows.Scan(
			&e.ID, &e.EventID, &e.TenantID, &e.AggregateType, &e.AggregateID,
			&e.EventType, &e.Payload, &e.Attempts, &e.MaxAttempts,
		); err != nil {
			return nil, err
		}
		events = append(events, e)
	}
	return events, rows.Err()
}

func (r *Repository) MarkSent(ctx context.Context, id int64) error {
	const q = `
		UPDATE outbox_events
		SET status = 'SENT',
		    sent_at = NOW(),
		    updated_at = NOW(),
		    last_error = NULL
		WHERE id = $1
	`
	_, err := r.db.Exec(ctx, q, id)
	return err
}

// MarkFailed incrementa attempts; si alcanza max_attempts pasa a DEAD_LETTER,
// de lo contrario vuelve a PENDING con next_attempt_at calculado con Backoff+Jitter.
func (r *Repository) MarkFailed(
	ctx context.Context,
	id int64,
	nextAttempt time.Time,
	errMsg string,
) error {
	const q = `
		UPDATE outbox_events
		SET attempts = attempts + 1,
		    status = CASE
		        WHEN attempts + 1 >= max_attempts THEN 'DEAD_LETTER'
		        ELSE 'PENDING'
		    END,
		    next_attempt_at = $2,
		    last_error = $3,
		    updated_at = NOW()
		WHERE id = $1
	`
	_, err := r.db.Exec(ctx, q, id, nextAttempt, errMsg)
	return err
}

func (r *Repository) Reschedule(
	ctx context.Context,
	id int64,
	nextAttempt time.Time,
	errMsg string,
) error {

	const q = `
        UPDATE outbox_events
        SET status = 'PENDING',
            next_attempt_at = $2,
            last_error = $3,
            updated_at = NOW()
        WHERE id = $1
          AND status = 'PROCESSING'
    `

	_, err := r.db.Exec(
		ctx,
		q,
		id,
		nextAttempt,
		errMsg,
	)

	return err
}

func (r *Repository) ReclaimStuckEvents(ctx context.Context, staleAfter time.Duration) (int64, error) {
	const query = `
		UPDATE outbox_events
		SET status = 'PENDING',
		    next_attempt_at = NOW(),
		    updated_at = NOW()
		WHERE status = 'PROCESSING'
		  AND updated_at < NOW() - ($1 * INTERVAL '1 millisecond')
	`

	tag, err := r.db.Exec(ctx, query, staleAfter.Milliseconds())
	if err != nil {
		return 0, fmt.Errorf("reclaim stuck events: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) ListDeadLetters(ctx context.Context, limit int) ([]Event, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}

	const query = `
		SELECT id, event_id, tenant_id, aggregate_type, aggregate_id, event_type, payload, status, attempts, max_attempts,
		       COALESCE(last_error, ''), next_attempt_at, created_at
		FROM outbox_events
		WHERE status = 'DEAD_LETTER'
		ORDER BY created_at DESC
		LIMIT $1
	`

	rows, err := r.db.Query(ctx, query, limit)
	if err != nil {
		return nil, fmt.Errorf("list dead letters: %w", err)
	}
	defer rows.Close()

	events := make([]Event, 0)
	for rows.Next() {
		var evt Event
		if err := rows.Scan(
			&evt.ID,
			&evt.EventID,
			&evt.TenantID,
			&evt.AggregateType,
			&evt.AggregateID,
			&evt.EventType,
			&evt.Payload,
			&evt.Status,
			&evt.Attempts,
			&evt.MaxAttempts,
			&evt.LastError,
			&evt.NextAttemptAt,
			&evt.CreatedAt,
		); err != nil {
			return nil, fmt.Errorf("scan dead letter: %w", err)
		}
		events = append(events, evt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate dead letters: %w", err)
	}

	return events, nil
}

func (r *Repository) ReplayDeadLetter(ctx context.Context, eventID string) error {
	const query = `
		UPDATE outbox_events
		SET status = 'PENDING',
		    attempts = 0,
		    last_error = NULL,
		    next_attempt_at = NOW(),
		    updated_at = NOW()
		WHERE event_id = $1
		  AND status = 'DEAD_LETTER'
	`

	tag, err := r.db.Exec(ctx, query, eventID)
	if err != nil {
		return fmt.Errorf("replay dead letter: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return ErrDeadLetterNotFound
	}
	return nil
}
