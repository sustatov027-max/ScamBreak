package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
)

type NotificationRepository interface {
	Insert(ctx context.Context, n *domain.Notification) error
	WithTx(tx pgx.Tx) *NotificationRepo
}

type NotificationRepo struct {
	pool *pgxpool.Pool
	db   DBTX
}

func NewNotificationRepository(pool *pgxpool.Pool) *NotificationRepo {
	return &NotificationRepo{
		pool: pool,
		db:   pool,
	}
}

func (r *NotificationRepo) WithTx(tx pgx.Tx) *NotificationRepo {
	return &NotificationRepo{
		pool: r.pool,
		db:   tx,
	}
}

func (r *NotificationRepo) Insert(ctx context.Context, n *domain.Notification) error {
	query := `
		INSERT INTO notification (incident_id, user_uid, payment_uid, channel, recipient, subject, content, status, error_message, sent_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, now())
		RETURNING id, uid, created_at;
	`

	err := r.db.QueryRow(ctx, query,
		n.IncidentID,
		n.UserUID,
		n.PaymentUID,
		n.Channel,
		n.Recipient,
		n.Subject,
		n.Content,
		n.Status,
		n.ErrorMessage,
		n.SentAt,
	).Scan(&n.ID, &n.UID, &n.CreatedAt)
	if err != nil {
		return fmt.Errorf("ошибка вставки notification: %w", err)
	}

	return nil
}
