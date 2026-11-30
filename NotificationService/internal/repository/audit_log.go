package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
)

type AuditLogRepository interface {
	Insert(ctx context.Context, log *domain.AuditLog) error
	InsertIgnoreDuplicate(ctx context.Context, log *domain.AuditLog) error
	GetEventChainByPaymentUID(ctx context.Context, paymentUID uuid.UUID) ([]domain.AuditLog, error)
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

// InsertIgnoreDuplicate идемпотентно сохраняет событие в audit_log (ON CONFLICT DO NOTHING)
func (r *AuditLogRepo) InsertIgnoreDuplicate(ctx context.Context, log *domain.AuditLog) error {
	query := `
		INSERT INTO audit_log (event_id, event_type, aggregate_id, payload, status, error_message, processed_at)
		VALUES ($1, $2, $3, $4, $5, $6, now())
		ON CONFLICT (event_id) DO NOTHING;
	`

	_, err := r.db.Exec(ctx, query,
		log.EventID,
		log.EventType,
		log.AggregateID,
		log.Payload,
		log.Status,
		log.ErrorMessage,
	)
	if err != nil {
		return fmt.Errorf("ошибка вставки audit_log (ON CONFLICT DO NOTHING): %w", err)
	}

	return nil
}

// GetEventChainByPaymentUID восстанавливает цепочку событий платежа в хронологическом порядке
func (r *AuditLogRepo) GetEventChainByPaymentUID(ctx context.Context, paymentUID uuid.UUID) ([]domain.AuditLog, error) {
	query := `
		SELECT id, event_id, event_type, aggregate_id, payload, status, error_message, processed_at
		FROM audit_log
		WHERE aggregate_id = $1
		ORDER BY processed_at ASC, id ASC;
	`

	rows, err := r.db.Query(ctx, query, paymentUID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения цепочки событий по payment_uid: %w", err)
	}
	defer rows.Close()

	var chain []domain.AuditLog
	for rows.Next() {
		var item domain.AuditLog
		if err := rows.Scan(
			&item.ID,
			&item.EventID,
			&item.EventType,
			&item.AggregateID,
			&item.Payload,
			&item.Status,
			&item.ErrorMessage,
			&item.ProcessedAt,
		); err != nil {
			return nil, fmt.Errorf("ошибка сканирования audit_log: %w", err)
		}
		chain = append(chain, item)
	}

	return chain, rows.Err()
}
