package sender

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
)

// Message структура почтового сообщения
type Message struct {
	To          string // адрес получателя (или несколько через запятую)
	Subject     string // тема письма
	Body        string // тело письма (HTML или текст)
	ContentType string // "text/html" (по умолчанию) или "text/plain"
}

// Sender единый интерфейс отправщика уведомлений
type Sender interface {
	Send(ctx context.Context, msg Message) error
}

// InternalSender логирует отправку уведомлений без отправки по сети
type InternalSender struct {
	log *slog.Logger
}

// NewInternalSender создает экземпляр InternalSender
func NewInternalSender(log *slog.Logger) *InternalSender {
	return &InternalSender{log: log}
}

// Send логирует факт отправки сообщения
func (s *InternalSender) Send(ctx context.Context, msg Message) error {
	s.log.Info("внутренняя отправка уведомления",
		slog.String("recipient", msg.To),
		slog.String("subject", msg.Subject),
	)
	return nil
}

// TestMailSender сохраняет сообщения в памяти для проверки в тестах
type TestMailSender struct {
	mu         sync.RWMutex
	sent       []Message
	shouldFail bool
}

// NewTestMailSender создает экземпляр TestMailSender
func NewTestMailSender() *TestMailSender {
	return &TestMailSender{
		sent: make([]Message, 0),
	}
}

// Send сохраняет сообщение в памяти либо возвращает ошибку при shouldFail = true
func (s *TestMailSender) Send(ctx context.Context, msg Message) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.shouldFail {
		return fmt.Errorf("ошибка отправки (симуляция сбоя SMTP)")
	}

	s.sent = append(s.sent, msg)
	return nil
}

// GetSent возвращает копию списка отправленных сообщений
func (s *TestMailSender) GetSent() []Message {
	s.mu.RLock()
	defer s.mu.RUnlock()
	res := make([]Message, len(s.sent))
	copy(res, s.sent)
	return res
}

// SetShouldFail включает или выключает симуляцию сбоя
func (s *TestMailSender) SetShouldFail(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.shouldFail = fail
}

// Clear очищает историю отправленных сообщений
func (s *TestMailSender) Clear() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = s.sent[:0]
}
