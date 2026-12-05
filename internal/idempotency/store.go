package idempotency

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrHashMismatch = errors.New("idempotency key reused with different payload")
	ErrInProgress   = errors.New("request with this idempotency key is already in progress")
)

type StoredResponse struct {
	Found        bool
	Status       string
	RequestHash  string
	ResponseCode int
	ResponseBody json.RawMessage
}

type Store struct {
	db *pgxpool.Pool
}

func NewStore(db *pgxpool.Pool) *Store {
	return &Store{db: db}
}

// HashPayload calcula el SHA-256 del cuerpo para validar que reintentos
// con la misma clave correspondan a la misma petición.
func HashPayload(raw []byte) string {
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// Acquire intenta reclamar la clave de idempotencia en estado IN_PROGRESS.
// Si ya existe, retorna StoredResponse con Found=true (o un error de conflicto/hash).
func (s *Store) Acquire(ctx context.Context, key, tenantID, reqHash string) (StoredResponse, error) {
	insertQuery := `
		INSERT INTO idempotency_keys (idempotency_key, tenant_id, request_hash, status)
		VALUES ($1, $2, $3, 'IN_PROGRESS')
		ON CONFLICT (idempotency_key) DO NOTHING
		RETURNING idempotency_key
	`

	var inserted string
	err := s.db.QueryRow(ctx, insertQuery, key, tenantID, reqHash).Scan(&inserted)
	if err == nil {
		return StoredResponse{
			Found:       false,
			Status:      "IN_PROGRESS",
			RequestHash: reqHash,
		}, nil
	}

	if !errors.Is(err, pgx.ErrNoRows) {
		return StoredResponse{}, fmt.Errorf("idempotency insert failed: %w", err)
	}

	// La clave ya existía: recuperamos su estado y respuesta previa
	var existing StoredResponse
	var respCode *int
	var respBody []byte

	selectQuery := `
		SELECT request_hash, status, response_code, response_body
		FROM idempotency_keys
		WHERE idempotency_key = $1
	`
	err = s.db.QueryRow(ctx, selectQuery, key).Scan(
		&existing.RequestHash,
		&existing.Status,
		&respCode,
		&respBody,
	)
	if err != nil {
		return StoredResponse{}, fmt.Errorf("idempotency select failed: %w", err)
	}

	existing.Found = true
	if respCode != nil {
		existing.ResponseCode = *respCode
	}
	if len(respBody) > 0 {
		existing.ResponseBody = json.RawMessage(respBody)
	}

	if existing.RequestHash != reqHash {
		return existing, ErrHashMismatch
	}
	if existing.Status == "IN_PROGRESS" {
		return existing, ErrInProgress
	}

	return existing, nil
}

// Complete guarda el resultado final de la operación para devolverlo en reintentos futuros.
func (s *Store) Complete(ctx context.Context, key, status string, code int, body json.RawMessage) error {
	updateQuery := `
		UPDATE idempotency_keys
		SET status = $2,
		    response_code = $3,
		    response_body = $4,
		    updated_at = NOW()
		WHERE idempotency_key = $1
	`
	if _, err := s.db.Exec(ctx, updateQuery, key, status, code, body); err != nil {
		return fmt.Errorf("idempotency complete failed: %w", err)
	}
	return nil
}
