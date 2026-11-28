package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
)

type IncidentRepository interface {
	Insert(ctx context.Context, incident *domain.Incident) error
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
