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
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/service"
)

// PaymentStatusConsumer читает топик payment.status-changed
type PaymentStatusConsumer struct {
	reader    *kafka.Reader
	processor service.EventProcessor
	log       *slog.Logger
}

func NewPaymentStatusConsumer(
	brokers []string,
	groupID string,
	processor service.EventProcessor,
	log *slog.Logger,
) *PaymentStatusConsumer {
	reader := kafka.NewReader(kafka.ReaderConfig{
		Brokers:        brokers,
		GroupID:        groupID,
		Topic:          domain.TopicPaymentStatusChanged,
		CommitInterval: 0, // Ручной коммит смещений
		StartOffset:    kafka.FirstOffset,
	})

	return &PaymentStatusConsumer{
		reader:    reader,
		processor: processor,
		log:       log,
	}
}

func (c *PaymentStatusConsumer) Run(ctx context.Context) error {
	c.log.Info("Запуск PaymentStatusConsumer...", slog.String("topic", domain.TopicPaymentStatusChanged))

	for {
		msg, err := c.reader.FetchMessage(ctx)
		if err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, io.EOF) {
				return nil
			}
			c.log.Error("ошибка чтения сообщения из payment.status-changed", slog.String("error", err.Error()))
			time.Sleep(100 * time.Millisecond)
			continue
		}

		var event domain.PaymentStatusChangedEvent
		if err := json.Unmarshal(msg.Value, &event); err != nil {
			c.log.Error("ошибка демаршалинга payment.status-changed", slog.String("error", err.Error()))
			_ = c.reader.CommitMessages(ctx, msg)
			continue
		}

		if err := c.processor.ProcessPaymentStatusChanged(ctx, event, msg.Value); err != nil {
			c.log.Error("ошибка обработки payment.status-changed", slog.String("error", err.Error()))
			continue
		}

		if err := c.reader.CommitMessages(ctx, msg); err != nil {
			c.log.Error("ошибка коммита смещения payment.status-changed", slog.String("error", err.Error()))
		}
	}
}

func (c *PaymentStatusConsumer) Close() error {
	return c.reader.Close()
}
