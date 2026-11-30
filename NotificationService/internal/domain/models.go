package domain

import (
	"errors"
	"time"

	"github.com/google/uuid"
)

var (
	ErrDuplicateEvent        = errors.New("дубликат события: event_id уже зафиксирован в audit_log")
	ErrIncidentNotFound      = errors.New("инцидент не найден")
	ErrNotificationNotFound  = errors.New("уведомление не найдено")
	ErrInvalidIncidentStatus = errors.New("недопустимый статус инцидента")
)

// Константы статусов инцидентов
const (
	IncidentStatusOpen     = "OPEN"
	IncidentStatusInReview = "IN_REVIEW"
	IncidentStatusResolved = "RESOLVED"
	IncidentStatusClosed   = "CLOSED"
)

// IsValidIncidentStatus проверяет корректность статуса инцидента
func IsValidIncidentStatus(status string) bool {
	switch status {
	case IncidentStatusOpen, IncidentStatusInReview, IncidentStatusResolved, IncidentStatusClosed:
		return true
	default:
		return false
	}
}

type AuditLog struct {
	ID           int64      `json:"id"`
	EventID      uuid.UUID  `json:"event_id"`
	EventType    string     `json:"event_type"`
	AggregateID  *uuid.UUID `json:"aggregate_id,omitempty"`
	Payload      []byte     `json:"payload"`
	Status       string     `json:"status"`
	ErrorMessage *string    `json:"error_message,omitempty"`
	ProcessedAt  time.Time  `json:"processed_at"`
}

type Incident struct {
	ID           int64     `json:"id"`
	UID          uuid.UUID `json:"uid"`
	PaymentUID   uuid.UUID `json:"payment_uid"`
	UserUID      uuid.UUID `json:"user_uid"`
	IncidentType string    `json:"incident_type"`
	RiskScore    int       `json:"risk_score"`
	RiskLevel    string    `json:"risk_level"`
	Status       string    `json:"status"`
	Details      []byte    `json:"details"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

type Notification struct {
	ID           int64      `json:"id"`
	UID          uuid.UUID  `json:"uid"`
	IncidentID   *int64     `json:"incident_id,omitempty"`
	UserUID      uuid.UUID  `json:"user_uid"`
	PaymentUID   *uuid.UUID `json:"payment_uid,omitempty"`
	Channel      string     `json:"channel"`
	Recipient    string     `json:"recipient"`
	Subject      string     `json:"subject"`
	Content      string     `json:"content"`
	Status       string     `json:"status"`
	ErrorMessage *string    `json:"error_message,omitempty"`
	SentAt       *time.Time `json:"sent_at,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
}
