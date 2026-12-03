package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"time"

	"github.com/segmentio/kafka-go"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/repository"
)

// AuditConsumer читает топики жизненного цикла платежа, для которых нет отдельного бизнес-консьюмера, и сохраняет аудит-лог
// (события payment.status-changed и fraud.suspicious.detected фиксируются в audit_log атомарно своими консьюмерами)
type AuditConsumer struct {
	reader    *kafka.Reader
	auditRepo repository.AuditLogRepository
	log       *slog.Logger
}

func NewAuditConsumer(
	brokers []string,
	groupID string,
	auditRepo repository.AuditLogRepository,
	log *slog.Logger,
) *AuditConsumer {
	topics := []string{
		domain.TopicPaymentCreated,
		domain.TopicFraudAnalysisCompleted,
	}

	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		GroupTopics:    topics,
		CommitInterval: 0,
		StartOffset:    kafka.FirstOffset,
	})

	return &AuditConsumer{
		reader:    reader,
		auditRepo: auditRepo,
		log:       log,
	}
}

func (c *AuditConsumer) Run(ctx context.Context) error {
	c.log.Info("Запуск AuditConsumer для топиков жизненного цикла платежа...", slog.Any("topics", []string{
		domain.TopicPaymentCreated,
		domain.TopicFraudAnalysisCompleted,
	}))

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
				return nil
			}
			c.log.Error("ошибка чтения сообщения аудита", slog.String("error", err.Error()))
			time.Sleep(100 * time.Millisecond)
			continue
		}

		var base domain.BaseEvent
		if err := json.Unmarshal(msg.Value, &base); err != nil {
			c.log.Error("ошибка демаршалинга события аудита",
				slog.String("topic", msg.Topic),
				slog.String("error", err.Error()),
			)
			_ = c.reader.CommitMessages(ctx, msg)
			continue
		}

		auditRecord := &domain.AuditLog{
			EventID:     base.EventID,
			EventType:   msg.Topic,
			AggregateID: &base.PaymentUID,
			Payload:     msg.Value,
			Status:      "SUCCESS",
		}

		// Идемпотентная запись (INSERT ... ON CONFLICT (event_id) DO NOTHING)
		if err := c.auditRepo.InsertIgnoreDuplicate(ctx, auditRecord); err != nil {
			c.log.Error("ошибка сохранения записи аудита",
				slog.String("event_id", base.EventID.String()),
				slog.String("topic", msg.Topic),
				slog.String("error", err.Error()),
			)
			continue
		}

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			c.log.Error("ошибка коммита смещения аудита", slog.String("error", err.Error()))
		}
	}
}

func (c *AuditConsumer) Close() error {
	return c.reader.Close()
}
