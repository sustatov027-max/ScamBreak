package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/dto"
)

type IncidentRepository interface {
	Insert(ctx context.Context, incident *domain.Incident) error
	FindByUID(ctx context.Context, uid uuid.UUID) (*domain.Incident, error)
	Find(ctx context.Context, f dto.IncidentFilter) ([]domain.Incident, int, error)
	UpdateStatus(ctx context.Context, uid uuid.UUID, status string) error
	WithTx(tx pgx.Tx) *IncidentRepo
}

type IncidentRepo struct {
	pool *pgxpool.Pool
	db   DBTX
}

func NewIncidentRepository(pool *pgxpool.Pool) *IncidentRepo {
	return &IncidentRepo{
		pool: pool,
		db:   pool,
	}
}

func (r *IncidentRepo) WithTx(tx pgx.Tx) *IncidentRepo {
	return &IncidentRepo{
		pool: r.pool,
		db:   tx,
	}
}

// Insert вставка инцидента в БД
func (r *IncidentRepo) Insert(ctx context.Context, incident *domain.Incident) error {
	query := `
		INSERT INTO incident (payment_uid, user_uid, incident_type, risk_score, risk_level, status, details, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now(), now())
		RETURNING id, uid, created_at, updated_at;
	`

	err := r.db.QueryRow(ctx, query,
		incident.PaymentUID,
		incident.UserUID,
		incident.IncidentType,
		incident.RiskScore,
		incident.RiskLevel,
		incident.Status,
		incident.Details,
	).Scan(&incident.ID, &incident.UID, &incident.CreatedAt, &incident.UpdatedAt)
	if err != nil {
		return fmt.Errorf("ошибка вставки incident: %w", err)
	}

	return nil
}

// FindByUID поиск инцидента по UID в БД
func (r *IncidentRepo) FindByUID(ctx context.Context, uid uuid.UUID) (*domain.Incident, error) {
	query := `
		SELECT id, uid, payment_uid, user_uid, incident_type, risk_score, risk_level, status, details, created_at, updated_at
		FROM incident
		WHERE uid = $1;
	`
	var inc domain.Incident
	err := r.db.QueryRow(ctx, query, uid).Scan(
		&inc.ID,
		&inc.UID,
		&inc.PaymentUID,
		&inc.UserUID,
		&inc.IncidentType,
		&inc.RiskScore,
		&inc.RiskLevel,
		&inc.Status,
		&inc.Details,
		&inc.CreatedAt,
		&inc.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrIncidentNotFound
		}
		return nil, fmt.Errorf("ошибка поиска инцидента по uid: %w", err)
	}
	return &inc, nil
}

// Find поиск инцидента с динамической фильтрацией, total и пагинацией
func (r *IncidentRepo) Find(ctx context.Context, f dto.IncidentFilter) ([]domain.Incident, int, error) {
	var conditions []string
	var args []any
	argIdx := 1
	// 1. Фильтр по пользователю
	if f.UserUID != nil && *f.UserUID != uuid.Nil {
		conditions = append(conditions, fmt.Sprintf("user_uid = $%d", argIdx))
		args = append(args, *f.UserUID)
		argIdx++
	}
	// 2. Фильтр по периоду (от / до)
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
	// 3. Фильтр по риску (уровень и/или диапазон баллов)
	if f.RiskLevel != nil && strings.TrimSpace(*f.RiskLevel) != "" {
		conditions = append(conditions, fmt.Sprintf("risk_level = $%d", argIdx))
		args = append(args, strings.ToUpper(strings.TrimSpace(*f.RiskLevel)))
		argIdx++
	}
	if f.MinRiskScore != nil {
		conditions = append(conditions, fmt.Sprintf("risk_score >= $%d", argIdx))
		args = append(args, *f.MinRiskScore)
		argIdx++
	}
	if f.MaxRiskScore != nil {
		conditions = append(conditions, fmt.Sprintf("risk_score <= $%d", argIdx))
		args = append(args, *f.MaxRiskScore)
		argIdx++
	}
	// 4. Фильтр по статусу
	if f.Status != nil && strings.TrimSpace(*f.Status) != "" {
		conditions = append(conditions, fmt.Sprintf("status = $%d", argIdx))
		args = append(args, strings.ToUpper(strings.TrimSpace(*f.Status)))
		argIdx++
	}
	// 5. Фильтр по типу инцидента
	if f.IncidentType != nil && strings.TrimSpace(*f.IncidentType) != "" {
		conditions = append(conditions, fmt.Sprintf("incident_type = $%d", argIdx))
		args = append(args, strings.TrimSpace(*f.IncidentType))
		argIdx++
	}
	whereClause := ""
	if len(conditions) > 0 {
		whereClause = "WHERE " + strings.Join(conditions, " AND ")
	}
	// Подсчет общего количества записей (Total)
	countQuery := fmt.Sprintf("SELECT COUNT(*) FROM incident %s;", whereClause)
	var total int
	if err := r.db.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("ошибка подсчета инцидентов: %w", err)
	}
	if total == 0 {
		return []domain.Incident{}, 0, nil
	}
	// Настройка пагинации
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
	// Выборка страницы записей
	dataQuery := fmt.Sprintf(`
		SELECT id, uid, payment_uid, user_uid, incident_type, risk_score, risk_level, status, details, created_at, updated_at
		FROM incident
		%s
		ORDER BY created_at DESC
		LIMIT $%d OFFSET $%d;
	`, whereClause, argIdx, argIdx+1)
	args = append(args, pageSize, offset)
	rows, err := r.db.Query(ctx, dataQuery, args...)
	if err != nil {
		return nil, 0, fmt.Errorf("ошибка выборки инцидентов: %w", err)
	}
	defer rows.Close()
	incidents := make([]domain.Incident, 0, pageSize)
	for rows.Next() {
		var inc domain.Incident
		if err := rows.Scan(
			&inc.ID,
			&inc.UID,
			&inc.PaymentUID,
			&inc.UserUID,
			&inc.IncidentType,
			&inc.RiskScore,
			&inc.RiskLevel,
			&inc.Status,
			&inc.Details,
			&inc.CreatedAt,
			&inc.UpdatedAt,
		); err != nil {
			return nil, 0, fmt.Errorf("ошибка сканирования инцидента: %w", err)
		}
		incidents = append(incidents, inc)
	}
	return incidents, total, rows.Err()
}

// UpdateStatus обновляет статус инцидента
func (r *IncidentRepo) UpdateStatus(ctx context.Context, uid uuid.UUID, status string) error {
	query := `
		UPDATE incident
		SET status = $1, updated_at = now()
		WHERE uid = $2;
	`
	cmdTag, err := r.db.Exec(ctx, query, strings.ToUpper(strings.TrimSpace(status)), uid)
	if err != nil {
		return fmt.Errorf("ошибка обновления статуса инцидента: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		return domain.ErrIncidentNotFound
	}
	return nil
}
