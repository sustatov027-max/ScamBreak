package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/repository"
)

type EventProcessor interface {
	ProcessPaymentStatusChanged(ctx context.Context, e domain.PaymentStatusChangedEvent, raw []byte) error
	ProcessSuspiciousActivity(ctx context.Context, e domain.SuspiciousActivityDetectedEvent, raw []byte) error
}

type NotificationService struct {
	pool          *pgxpool.Pool
	audits        repository.AuditLogRepository
	incidents     repository.IncidentRepository
	notifications repository.NotificationRepository
	log           *slog.Logger
}

func NewNotificationService(
	pool *pgxpool.Pool,
	audits repository.AuditLogRepository,
	incidents repository.IncidentRepository,
	notifications repository.NotificationRepository,
	log *slog.Logger,
) *NotificationService {
	return &NotificationService{
		pool:          pool,
		audits:        audits,
		incidents:     incidents,
		notifications: notifications,
		log:           log,
	}
}

// ProcessPaymentStatusChanged обрабатывает событие изменения статуса платежа атомарно в транзакции
func (s *NotificationService) ProcessPaymentStatusChanged(ctx context.Context, e domain.PaymentStatusChangedEvent, raw []byte) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ошибка открытия транзакции: %w", err)
	}
	defer tx.Rollback(ctx)

	audits := s.audits.WithTx(tx)
	notifications := s.notifications.WithTx(tx)

	// 1. Проверка идемпотентности и фиксация в audit_log
	audit := &domain.AuditLog{
		EventID:     e.EventID,
		EventType:   domain.TopicPaymentStatusChanged,
		AggregateID: &e.PaymentUID,
		Payload:     raw,
		Status:      "SUCCESS",
	}

	if err := audits.Insert(ctx, audit); err != nil {
		if errors.Is(err, domain.ErrDuplicateEvent) {
			s.log.Warn("событие payment.status-changed уже обработано (дубликат event_id), отклонение",
				slog.String("event_id", e.EventID.String()),
				slog.String("payment_uid", e.PaymentUID.String()),
			)
			// Дубль отклонен, откат транзакции и возврат nil для коммита смещения в Kafka
			return nil
		}
		return fmt.Errorf("ошибка фиксации в audit_log: %w", err)
	}

	// 2. Создание уведомления о статусе платежа
	subject := fmt.Sprintf("Статус платежа изменен на %s", e.NewStatus)
	content := fmt.Sprintf("Платеж %s изменил статус: %s -> %s (уровень риска: %s)",
		e.PaymentUID, e.OldStatus, e.NewStatus, e.RiskLevel)

	notification := &domain.Notification{
		UserUID:    e.UserUID,
		PaymentUID: &e.PaymentUID,
		Channel:    "EMAIL",
		Recipient:  e.UserUID.String(),
		Subject:    subject,
		Content:    content,
		Status:     "PENDING",
	}

	if err := notifications.Insert(ctx, notification); err != nil {
		s.log.Error("ошибка сохранения уведомления", slog.String("error", err.Error()))
		return fmt.Errorf("ошибка создания уведомления: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("ошибка фиксации транзакции: %w", err)
	}

	s.log.Info("уведомление о смене статуса платежа успешно создано",
		slog.String("payment_uid", e.PaymentUID.String()),
		slog.String("new_status", e.NewStatus),
	)

	return nil
}

// ProcessSuspiciousActivity обрабатывает событие обнаружения подозрительной активности атомарно в транзакции
func (s *NotificationService) ProcessSuspiciousActivity(ctx context.Context, e domain.SuspiciousActivityDetectedEvent, raw []byte) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("ошибка открытия транзакции: %w", err)
	}
	defer tx.Rollback(ctx)

	audits := s.audits.WithTx(tx)
	incidents := s.incidents.WithTx(tx)
	notifications := s.notifications.WithTx(tx)

	// 1. Проверка идемпотентности и фиксация в audit_log
	audit := &domain.AuditLog{
		EventID:     e.EventID,
		EventType:   domain.TopicFraudSuspiciousDetected,
		AggregateID: &e.PaymentUID,
		Payload:     raw,
		Status:      "SUCCESS",
	}

	if err := audits.Insert(ctx, audit); err != nil {
		if errors.Is(err, domain.ErrDuplicateEvent) {
			s.log.Warn("событие fraud.suspicious.detected уже обработано (дубликат event_id), отклонение",
				slog.String("event_id", e.EventID.String()),
				slog.String("payment_uid", e.PaymentUID.String()),
			)
			// Дубль отклонен, откат и возврат nil
			return nil
		}
		return fmt.Errorf("ошибка фиксации в audit_log: %w", err)
	}

	// 2. Регистрация инцидента безопасности
	detailsJSON, _ := json.Marshal(map[string]any{
		"amount":          e.Amount,
		"currency":        e.Currency,
		"triggered_rules": e.TriggeredRules,
		"detected_at":     e.DetectedAt,
	})

	incident := &domain.Incident{
		PaymentUID:   e.PaymentUID,
		UserUID:      e.UserUID,
		IncidentType: e.IncidentType,
		RiskScore:    e.RiskScore,
		RiskLevel:    e.RiskLevel,
		Status:       "OPEN",
		Details:      detailsJSON,
	}

	if err := incidents.Insert(ctx, incident); err != nil {
		s.log.Error("ошибка регистрации инцидента", slog.String("error", err.Error()))
		return fmt.Errorf("ошибка регистрации инцидента: %w", err)
	}

	// 3. Формирование срочного уведомления
	subject := fmt.Sprintf("Внимание: подозрительная активность по платежу %s", e.PaymentUID)
	content := fmt.Sprintf("Обнаружен инцидент %s (уровень риска: %s, скоринг: %d). Платеж на сумму %.2f %s передан на проверку.",
		e.IncidentType, e.RiskLevel, e.RiskScore, e.Amount, e.Currency)

	notification := &domain.Notification{
		IncidentID: &incident.ID,
		UserUID:    e.UserUID,
		PaymentUID: &e.PaymentUID,
		Channel:    "EMAIL",
		Recipient:  e.UserUID.String(),
		Subject:    subject,
		Content:    content,
		Status:     "PENDING",
	}

	if err := notifications.Insert(ctx, notification); err != nil {
		s.log.Error("ошибка сохранения уведомления об инциденте", slog.String("error", err.Error()))
		return fmt.Errorf("ошибка создания уведомления: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("ошибка фиксации транзакции: %w", err)
	}

	s.log.Info("инцидент и уведомление о подозрительной активности успешно зарегистрированы",
		slog.String("incident_uid", incident.UID.String()),
		slog.String("payment_uid", e.PaymentUID.String()),
		slog.String("incident_type", e.IncidentType),
	)

	return nil
}
