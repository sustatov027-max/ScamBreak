package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
)

type AuditLogRepository interface {
	Insert(ctx context.Context, log *domain.AuditLog) error
	WithTx(tx pgx.Tx) *AuditLogRepo
}

type AuditLogRepo struct {
	pool *pgxpool.Pool
	db   DBTX
}

func NewAuditLogRepository(pool *pgxpool.Pool) *AuditLogRepo {
	return &AuditLogRepo{
		pool: pool,
		db:   pool,
	}
}

func (r *AuditLogRepo) WithTx(tx pgx.Tx) *AuditLogRepo {
	return &AuditLogRepo{
		pool: r.pool,
		db:   tx,
	}
}

func (r *AuditLogRepo) Insert(ctx context.Context, log *domain.AuditLog) error {
	query := `
		INSERT INTO audit_log (event_id, event_type, aggregate_id, payload, status, error_message, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		RETURNING id, processed_at;
	`

	err := r.db.QueryRow(ctx, query,
		log.EventID,
		log.EventType,
		log.AggregateID,
		log.Payload,
		log.Status,
		log.ErrorMessage,
	).Scan(&log.ID, &log.ProcessedAt)
	if err != nil {
		if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
			return domain.ErrDuplicateEvent
		}
		return fmt.Errorf("ошибка вставки в audit_log: %w", err)
	}

	return nil
}
