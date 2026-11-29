package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/dto"
)

type NotificationRepository interface {
	Insert(ctx context.Context, n *domain.Notification) error
	FindByUID(ctx context.Context, uid uuid.UUID) (*domain.Notification, error)
	ListByUser(ctx context.Context, userUID uuid.UUID, f dto.NotificationFilter) ([]domain.Notification, int, error)
	MarkRead(ctx context.Context, uid, userUID uuid.UUID) error
	MarkSent(ctx context.Context, id int64, sentAt time.Time) error
	MarkFailed(ctx context.Context, id int64, errorMessage string) error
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

// FindByUID находит уведомление по его UID
func (r *NotificationRepo) FindByUID(ctx context.Context, uid uuid.UUID) (*domain.Notification, error) {
	query := `
		SELECT id, uid, incident_id, user_uid, payment_uid, channel, recipient, subject, content, status, error_message, sent_at, created_at
		FROM notification
		WHERE uid = $1;
	`
	var n domain.Notification
	err := r.db.QueryRow(ctx, query, uid).Scan(
		&n.ID, &n.UID, &n.IncidentID, &n.UserUID, &n.PaymentUID,
		&n.Channel, &n.Recipient, &n.Subject, &n.Content, &n.Status,
		&n.ErrorMessage, &n.SentAt, &n.CreatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrNotificationNotFound
		}
		return nil, fmt.Errorf("ошибка поиска уведомления по uid: %w", err)
	}
	return &n, nil
}

// ListByUser возвращает список уведомлений пользователя с фильтрацией и пагинацией
func (r *NotificationRepo) ListByUser(
	ctx context.Context,
	userUID uuid.UUID,
	f dto.NotificationFilter,
) ([]domain.Notification, int, error) {
	conditions := []string{"user_uid = $1"}
	args := []any{userUID}
	argIdx := 2
	// Фильтр по статусу
	if f.Status != nil && strings.TrimSpace(*f.Status) != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, strings.ToUpper(strings.TrimSpace(*f.Status)))
		argIdx++
	}
	// Фильтр по каналу (EMAIL, SMS, etc.)
	if f.Channel != nil && strings.TrimSpace(*f.Channel) != "" {
		conditions = append(conditions, fmt.Sprintf("channel = $%d", argIdx))
		args = append(args, strings.ToUpper(strings.TrimSpace(*f.Channel)))
		argIdx++
	}
	// Фильтр по периоду
	if f.From != nil && !f.From.IsZero() {
		conditions = append(conditions, fmt.Sprintf("created_at >= $%d", argIdx))
		args = append(args, *f.From)
		argIdx++
	}
	if f.To != nil && !f.To.IsZero() {
		conditions = append(conditions, fmt.Sprintf("created_at <= $%d", argIdx))
		args = append(args, *f.To)
		argIdx++
	}
	whereClause := "WHERE " + strings.Join(conditions, " AND ")
	// Подсчет Total для пользователя
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM notification %s;", whereClause)
	var total int
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("ошибка подсчета уведомлений: %w", err)
	}
	if total == 0 {
		return []domain.Notification{}, 0, nil
	}
	// Пагинация
	page := f.Page
	if page < 1 {
		page = 1
	}
	pageSize := f.PageSize
	if pageSize < 1 {
		pageSize = 20
	} else if pageSize > 100 {
		pageSize = 100
	}
	offset := (page - 1) * pageSize
	dataQuery := fmt.Sprintf(`
		SELECT id, uid, incident_id, user_uid, payment_uid, channel, recipient, subject, content, status, error_message, sent_at, created_at
		FROM notification
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d;
	`, whereClause, argIdx, argIdx+1)
	args = append(args, pageSize, offset)
	rows, err := r.db.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("ошибка выборки уведомлений: %w", err)
	}
	defer rows.Close()
	notifications := make([]domain.Notification, 0, pageSize)
	for rows.Next() {
		var n domain.Notification
		if err := rows.Scan(
			&n.ID, &n.UID, &n.IncidentID, &n.UserUID, &n.PaymentUID,
			&n.Channel, &n.Recipient, &n.Subject, &n.Content, &n.Status,
			&n.ErrorMessage, &n.SentAt, &n.CreatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("ошибка сканирования notification: %w", err)
		}
		notifications = append(notifications, n)
	}
	return notifications, total, rows.Err()
}

// MarkRead ставит отметку READ уведомлению пользователя
func (r *NotificationRepo) MarkRead(ctx context.Context, uid, userUID uuid.UUID) error {
	query := `
		UPDATE notification
		SET status = 'READ'
		WHERE uid = $1 AND user_uid = $2;
	`
	cmdTag, err := r.db.Exec(ctx, query, uid, userUID)
	if err != nil {
		return fmt.Errorf("ошибка обновления статуса уведомления: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return domain.ErrNotificationNotFound
	}
	return nil
}

// MarkSent переводит статус уведомления в SENT и фиксирует время отправки
func (r *NotificationRepo) MarkSent(ctx context.Context, id int64, sentAt time.Time) error {
	query := `
		UPDATE notification
		SET status = CASE WHEN status = 'READ' THEN 'READ' ELSE 'SENT' END,
		    sent_at = $1,
		    error_message = NULL
		WHERE id = $2;
	`
	_, err := r.db.Exec(ctx, query, sentAt, id)
	if err != nil {
		return fmt.Errorf("ошибка обновления статуса SENT: %w", err)
	}
	return nil
}

// MarkFailed переводит статус уведомления в FAILED и сохраняет текст ошибки
func (r *NotificationRepo) MarkFailed(ctx context.Context, id int64, errorMessage string) error {
	query := `
		UPDATE notification
		SET status = 'FAILED', error_message = $1
		WHERE id = $2;
	`
	_, err := r.db.Exec(ctx, query, errorMessage, id)
	if err != nil {
		return fmt.Errorf("ошибка обновления статуса FAILED: %w", err)
	}
	return nil
}
