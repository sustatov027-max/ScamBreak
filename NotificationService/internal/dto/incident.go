package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// IncidentFilter содержит параметры для фильтрации и пагинации инцидентов
type IncidentFilter struct {
	UserUID      *uuid.UUID `form:"user_uid"`
	From         *time.Time `form:"from" time_format:"2006-01-02T15:04:05Z07:00"`
	To           *time.Time `form:"to" time_format:"2006-01-02T15:04:05Z07:00"`
	RiskLevel    *string    `form:"risk_level"`     // LOW, MEDIUM, HIGH, CRITICAL
	MinRiskScore *int       `form:"min_risk_score"` // 0-100
	MaxRiskScore *int       `form:"max_risk_score"` // 0-100
	Status       *string    `form:"status"`         // OPEN, IN_REVIEW, RESOLVED, CLOSED
	IncidentType *string    `form:"incident_type"`  // e.g. SUSPICIOUS_PAYMENT, HIGH_AMOUNT
	Page         int        `form:"page"`           // по умолчанию 1
	PageSize     int        `form:"page_size"`      // по умолчанию 20, максимум 100
}

// IncidentResponse структура ответа информации об инциденте
type IncidentResponse struct {
	UID          uuid.UUID       `json:"uid"`
	PaymentUID   uuid.UUID       `json:"payment_uid"`
	UserUID      uuid.UUID       `json:"user_uid"`
	IncidentType string          `json:"incident_type"`
	RiskScore    int             `json:"risk_score"`
	RiskLevel    string          `json:"risk_level"`
	Status       string          `json:"status"`
	Details      json.RawMessage `json:"details"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

// UpdateIncidentStatusRequest запрос на смену статуса инцидента
type UpdateIncidentStatusRequest struct {
	Status string `json:"status" binding:"required"`
}
