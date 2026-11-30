package domain

import (
	"time"

	"github.com/google/uuid"
)

const (
	TopicPaymentCreated          = "payment.created"
	TopicFraudAnalysisCompleted  = "fraud.analysis.completed"
	TopicPaymentStatusChanged    = "payment.status-changed"
	TopicFraudSuspiciousDetected = "fraud.suspicious.detected"
)

// BaseEvent универсальный заголовок для аудита событий
type BaseEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	PaymentUID uuid.UUID `json:"payment_uid"`
}

// PaymentStatusChangedEvent событие изменения статуса платежа из PaymentService
type PaymentStatusChangedEvent struct {
	EventID    uuid.UUID `json:"event_id"`
	PaymentUID uuid.UUID `json:"payment_uid"`
	UserUID    uuid.UUID `json:"user_uid"`
	UserEmail  string    `json:"user_email,omitempty"`
	OldStatus  string    `json:"old_status"`
	NewStatus  string    `json:"new_status"`
	RiskLevel  string    `json:"risk_level"`
	ChangedAt  time.Time `json:"changed_at"`
}

// SuspiciousActivityDetectedEvent событие обнаружения подозрительной активности из FraudService
type SuspiciousActivityDetectedEvent struct {
	EventID        uuid.UUID `json:"event_id"`
	PaymentUID     uuid.UUID `json:"payment_uid"`
	UserUID        uuid.UUID `json:"user_uid"`
	UserEmail      string    `json:"user_email,omitempty"`
	Amount         float64   `json:"amount"`
	Currency       string    `json:"currency"`
	RiskScore      int       `json:"risk_score"`
	RiskLevel      string    `json:"risk_level"`
	IncidentType   string    `json:"incident_type"`
	TriggeredRules []string  `json:"triggered_rules"`
	DetectedAt     time.Time `json:"detected_at"`
}
