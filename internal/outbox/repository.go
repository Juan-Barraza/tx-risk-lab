package outbox

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Event struct {
	ID            int64
	EventID       string
	TenantID      string
	AggregateType string
	AggregateID   string
	EventType     string
	Payload       json.RawMessage
	Attempts      int
	MaxAttempts   int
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
