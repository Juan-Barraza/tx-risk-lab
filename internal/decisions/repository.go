package decisions

import (
	"context"
	"fmt"
	"time"

	"github.com/Juan-Barraza/tx-risk-lab/internal/outbox"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AuditRecord struct {
	EventID     string
	TenantID    string
	AccountID   string
	Amount      float64
	DeviceID    string
	Velocity10m int64
	Decision    string
	Reason      string
	CreatedAt   time.Time
}

type Repository interface {
	SaveAuditWithOutbox(ctx context.Context, record AuditRecord, evt outbox.Event) error
}

type PostgresRepository struct {
	db         *pgxpool.Pool
	outboxRepo *outbox.Repository
}

func NewPostgresRepository(db *pgxpool.Pool, outboxRepo *outbox.Repository) *PostgresRepository {
	return &PostgresRepository{
		db:         db,
		outboxRepo: outboxRepo,
	}
}

func (r *PostgresRepository) SaveAuditWithOutbox(
	ctx context.Context,
	record AuditRecord,
	evt outbox.Event,
) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return fmt.Errorf("failed to begin transaction: %w", err)
	}

	defer func() {
		rollbackCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = tx.Rollback(rollbackCtx)
	}()

	const query = `
		INSERT INTO decision_audit (
			event_id, tenant_id, account_id, amount,
			device_id, velocity_10m, decision,
			reason, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (event_id) DO NOTHING
	`

	result, err := tx.Exec(
		ctx,
		query,
		record.EventID,
		record.TenantID,
		record.AccountID,
		record.Amount,
		record.DeviceID,
		record.Velocity10m,
		record.Decision,
		record.Reason,
		record.CreatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to insert decision_audit: %w", err)
	}

	// Si ya existía la auditoría, no duplicamos el evento en outbox.
	if result.RowsAffected() == 0 {
		return nil
	}

	if err := r.outboxRepo.InsertTx(ctx, tx, evt); err != nil {
		return fmt.Errorf("failed to insert outbox event: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("failed to commit decision transaction: %w", err)
	}

	return nil
}
