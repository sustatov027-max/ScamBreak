package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// AuditLogResponse структура ответа события из журнала аудита
type AuditLogResponse struct {
	ID           int64           `json:"id"`
	EventID      uuid.UUID       `json:"event_id"`
	EventType    string          `json:"event_type"`
	AggregateID  *uuid.UUID      `json:"aggregate_id,omitempty"`
	Payload      json.RawMessage `json:"payload"`
	Status       string          `json:"status"`
	ErrorMessage *string         `json:"error_message,omitempty"`
	ProcessedAt  time.Time       `json:"processed_at"`
}
