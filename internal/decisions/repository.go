package decisions

import (
	"context"
	"fmt"
	"time"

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
	SaveAudit(ctx context.Context, record AuditRecord) error
}

type PostgresRepository struct {
	db *pgxpool.Pool
}

func NewPostgresRepository(db *pgxpool.Pool) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) SaveAudit(ctx context.Context, record AuditRecord) error {
	query := `
		INSERT INTO decision_audit (
			event_id, tenant_id, account_id, amount, device_id,
			velocity_10m, decision, reason, created_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (event_id) DO NOTHING
	`

	_, err := r.db.Exec(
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

	return nil
}
