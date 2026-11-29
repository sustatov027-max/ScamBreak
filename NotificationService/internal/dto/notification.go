package dto

import (
	"time"

	"github.com/google/uuid"
)

// CreateNotificationRequest запрос на создание уведомления
type CreateNotificationRequest struct {
	UserUID    uuid.UUID  `json:"user_uid" binding:"required"`
	IncidentID *int64     `json:"incident_id,omitempty"`
	PaymentUID *uuid.UUID `json:"payment_uid,omitempty"`
	Channel    string     `json:"channel"` // EMAIL, SMS, PUSH (default: EMAIL)
	Recipient  string     `json:"recipient" binding:"required"`
	Subject    string     `json:"subject"`
	Content    string     `json:"content" binding:"required"`
}

// NotificationFilter параметры фильтрации и пагинации уведомлений пользователя
type NotificationFilter struct {
	Status   *string    `form:"status"`  // PENDING, SENT, READ, FAILED
	Channel  *string    `form:"channel"` // EMAIL, SMS, PUSH
	From     *time.Time `form:"from" time_format:"2006-01-02T15:04:05Z07:00"`
	To       *time.Time `form:"to" time_format:"2006-01-02T15:04:05Z07:00"`
	Page     int        `form:"page"`      // default 1
	PageSize int        `form:"page_size"` // default 20, max 100
}

// NotificationResponse структура ответа клиенту
type NotificationResponse struct {
	UID          uuid.UUID  `json:"uid"`
	IncidentID   *int64     `json:"incident_id,omitempty"`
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
