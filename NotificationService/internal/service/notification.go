package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/client"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/domain"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/dto"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/repository"
	"github.com/sustatov027-max/ScamBreak/pkg/pagination"
	"github.com/sustatov027-max/ScamBreak/pkg/sender"
)

type EventProcessor interface {
	ProcessPaymentStatusChanged(ctx context.Context, e domain.PaymentStatusChangedEvent, raw []byte) error
	ProcessSuspiciousActivity(ctx context.Context, e domain.SuspiciousActivityDetectedEvent, raw []byte) error
}

type NotificationManager interface {
	Create(ctx context.Context, req dto.CreateNotificationRequest) (*dto.NotificationResponse, error)
	ListByUser(ctx context.Context, userUID uuid.UUID, f dto.NotificationFilter) (*pagination.PagedResponse[dto.NotificationResponse], error)
	MarkRead(ctx context.Context, uid, userUID uuid.UUID) error
}

type IncidentManager interface {
	GetIncident(ctx context.Context, uid uuid.UUID) (*dto.IncidentResponse, error)
	ListIncidents(ctx context.Context, f dto.IncidentFilter) (*pagination.PagedResponse[dto.IncidentResponse], error)
	UpdateIncidentStatus(ctx context.Context, uid uuid.UUID, status string) (*dto.IncidentResponse, error)
}

type AuditLogReader interface {
	GetEventChain(ctx context.Context, paymentUID uuid.UUID) ([]dto.AuditLogResponse, error)
}

type NotificationService struct {
	pool          *pgxpool.Pool
	audits        repository.AuditLogRepository
	incidents     repository.IncidentRepository
	notifications repository.NotificationRepository
	users         client.UserClient
	sender        sender.Sender
	sendQueue     chan *domain.Notification
	workerCtx     context.Context
	workerCancel  context.CancelFunc
	workerWg      sync.WaitGroup
	log           *slog.Logger
}

func NewNotificationService(
	pool *pgxpool.Pool,
	audits repository.AuditLogRepository,
	incidents repository.IncidentRepository,
	notifications repository.NotificationRepository,
	users client.UserClient,
	snd sender.Sender,
	log *slog.Logger,
) *NotificationService {
	workerCtx, workerCancel := context.WithCancel(context.Background())
	s := &NotificationService{
		pool:          pool,
		audits:        audits,
		incidents:     incidents,
		notifications: notifications,
		users:         users,
		sender:        snd,
		sendQueue:     make(chan *domain.Notification, 1000),
		workerCtx:     workerCtx,
		workerCancel:  workerCancel,
		log:           log,
	}

	s.workerWg.Add(1)
	go s.worker()

	return s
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

			return nil
		}
		return fmt.Errorf("ошибка фиксации в audit_log: %w", err)
	}

	// 2. Создание уведомления о статусе платежа
	subject := fmt.Sprintf("ScamBreak: Обновление статуса платежа %s", e.PaymentUID.String()[:8])
	content := fmt.Sprintf(`<div style="font-family: Arial, sans-serif; line-height: 1.5; color: #333;">
<h2>ScamBreak: Уведомление о статусе платежа</h2>
<p>Здравствуйте!</p>
<p>Статус вашего платежа <b>%s</b> был обновлен:</p>
<ul>
  <li><b>Предыдущий статус:</b> %s</li>
  <li><b>Текущий статус:</b> %s</li>
  <li><b>Уровень риска:</b> %s</li>
</ul>
<p>Служба безопасности ScamBreak</p>
</div>`, e.PaymentUID, e.OldStatus, e.NewStatus, e.RiskLevel)

	recipient := s.resolveRecipient(ctx, e.UserUID, e.UserEmail)

	notification := &domain.Notification{
		UserUID:    e.UserUID,
		PaymentUID: &e.PaymentUID,
		Channel:    "EMAIL",
		Recipient:  recipient,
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

	// Асинхронная отправка уведомления после фиксации в БД
	s.dispatchAsync(notification)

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
	subject := fmt.Sprintf("ScamBreak: Внимание, подозрительная активность по платежу %s", e.PaymentUID.String()[:8])
	content := fmt.Sprintf(`<div style="font-family: Arial, sans-serif; line-height: 1.5; color: #333;">
<h2 style="color: #c9302c;">ScamBreak: Предупреждение службы безопасности</h2>
<p>Здравствуйте!</p>
<p>Система противодействия мошенничеству зафиксировала подозрительную операцию по платежу <b>%s</b>:</p>
<ul>
  <li><b>Тип инцидента:</b> %s</li>
  <li><b>Сумма платежа:</b> %.2f %s</li>
  <li><b>Уровень риска:</b> %s (скоринг: %d/100)</li>
</ul>
<p>Платеж временно передан на дополнительную проверку аналитиками безопасности.</p>
<p>Служба безопасности ScamBreak</p>
</div>`, e.PaymentUID, e.IncidentType, e.Amount, e.Currency, e.RiskLevel, e.RiskScore)

	recipient := s.resolveRecipient(ctx, e.UserUID, e.UserEmail)

	notification := &domain.Notification{
		IncidentID: &incident.ID,
		UserUID:    e.UserUID,
		PaymentUID: &e.PaymentUID,
		Channel:    "EMAIL",
		Recipient:  recipient,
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

	// Асинхронная отправка уведомления после фиксации в БД
	s.dispatchAsync(notification)

	s.log.Info("инцидент и уведомление о подозрительной активности успешно зарегистрированы",
		slog.String("incident_uid", incident.UID.String()),
		slog.String("payment_uid", e.PaymentUID.String()),
		slog.String("incident_type", e.IncidentType),
	)

	return nil
}

// Create создание уведомления
func (s *NotificationService) Create(
	ctx context.Context,
	req dto.CreateNotificationRequest,
) (*dto.NotificationResponse, error) {
	channel := strings.ToUpper(strings.TrimSpace(req.Channel))
	if channel == "" {
		channel = "EMAIL"
	}
	n := &domain.Notification{
		IncidentID: req.IncidentID,
		UserUID:    req.UserUID,
		PaymentUID: req.PaymentUID,
		Channel:    channel,
		Recipient:  req.Recipient,
		Subject:    req.Subject,
		Content:    req.Content,
		Status:     "PENDING",
	}
	if err := s.notifications.Insert(ctx, n); err != nil {
		return nil, fmt.Errorf("ошибка создания уведомления: %w", err)
	}

	// Асинхронная отправка уведомления получателю
	s.dispatchAsync(n)

	return s.toNotificationResponse(n), nil
}

// ListByUser возвращает список уведомлений пользователя с пагинацией
func (s *NotificationService) ListByUser(
	ctx context.Context,
	userUID uuid.UUID,
	f dto.NotificationFilter,
) (*pagination.PagedResponse[dto.NotificationResponse], error) {
	items, total, err := s.notifications.ListByUser(ctx, userUID, f)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения уведомлений пользователя: %w", err)
	}
	respItems := make([]dto.NotificationResponse, len(items))
	for i, item := range items {
		respItems[i] = *s.toNotificationResponse(&item)
	}
	page := f.Page
	if page < 1 {
		page = 1
	}
	pageSize := f.PageSize
	if pageSize < 1 {
		pageSize = 20
	}
	resp := pagination.NewPagedResponse(respItems, total, page, pageSize)
	return &resp, nil
}

// MarkRead ставит отметку о прочтении уведомления
func (s *NotificationService) MarkRead(ctx context.Context, uid, userUID uuid.UUID) error {
	if err := s.notifications.MarkRead(ctx, uid, userUID); err != nil {
		if errors.Is(err, domain.ErrNotificationNotFound) {
			return domain.ErrNotificationNotFound
		}
		return fmt.Errorf("ошибка отметки уведомления как прочитанного: %w", err)
	}
	s.log.Info("уведомление отмечено как прочитанное",
		slog.String("notification_uid", uid.String()),
		slog.String("user_uid", userUID.String()),
	)
	return nil
}

func (s *NotificationService) toNotificationResponse(n *domain.Notification) *dto.NotificationResponse {
	if n == nil {
		return nil
	}
	return &dto.NotificationResponse{
		UID:          n.UID,
		IncidentID:   n.IncidentID,
		PaymentUID:   n.PaymentUID,
		Channel:      n.Channel,
		Recipient:    n.Recipient,
		Subject:      n.Subject,
		Content:      n.Content,
		Status:       n.Status,
		ErrorMessage: n.ErrorMessage,
		SentAt:       n.SentAt,
		CreatedAt:    n.CreatedAt,
	}
}

// GetIncident возвращает информацию об инциденте по UID
func (s *NotificationService) GetIncident(ctx context.Context, uid uuid.UUID) (*dto.IncidentResponse, error) {
	inc, err := s.incidents.FindByUID(ctx, uid)
	if err != nil {
		if errors.Is(err, domain.ErrIncidentNotFound) {
			return nil, domain.ErrIncidentNotFound
		}
		return nil, fmt.Errorf("ошибка получения инцидента: %w", err)
	}

	return s.toIncidentResponse(inc), nil
}

// ListIncidents возвращает постраничный список инцидентов с фильтрацией
func (s *NotificationService) ListIncidents(
	ctx context.Context,
	f dto.IncidentFilter,
) (*pagination.PagedResponse[dto.IncidentResponse], error) {
	items, total, err := s.incidents.Find(ctx, f)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения списка инцидентов: %w", err)
	}

	respItems := make([]dto.IncidentResponse, len(items))
	for i, item := range items {
		respItems[i] = *s.toIncidentResponse(&item)
	}

	page := f.Page
	if page < 1 {
		page = 1
	}
	pageSize := f.PageSize
	if pageSize < 1 {
		pageSize = 20
	} else if pageSize > 100 {
		pageSize = 100
	}

	resp := pagination.NewPagedResponse(respItems, total, page, pageSize)
	return &resp, nil
}

// UpdateIncidentStatus проверяет права, валидирует и обновляет статус инцидента
func (s *NotificationService) UpdateIncidentStatus(
	ctx context.Context,
	uid uuid.UUID,
	status string,
) (*dto.IncidentResponse, error) {
	statusUpper := strings.ToUpper(strings.TrimSpace(status))
	if !domain.IsValidIncidentStatus(statusUpper) {
		return nil, domain.ErrInvalidIncidentStatus
	}

	if err := s.incidents.UpdateStatus(ctx, uid, statusUpper); err != nil {
		if errors.Is(err, domain.ErrIncidentNotFound) {
			return nil, domain.ErrIncidentNotFound
		}
		return nil, fmt.Errorf("ошибка обновления статуса инцидента: %w", err)
	}

	updated, err := s.incidents.FindByUID(ctx, uid)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения обновленного инцидента: %w", err)
	}

	s.log.Info("статус инцидента успешно изменен",
		slog.String("incident_uid", uid.String()),
		slog.String("new_status", statusUpper),
	)

	return s.toIncidentResponse(updated), nil
}

// GetEventChain возвращает хронологическую цепочку событий аудита по payment_uid
func (s *NotificationService) GetEventChain(
	ctx context.Context,
	paymentUID uuid.UUID,
) ([]dto.AuditLogResponse, error) {
	chain, err := s.audits.GetEventChainByPaymentUID(ctx, paymentUID)
	if err != nil {
		return nil, fmt.Errorf("ошибка получения цепочки событий: %w", err)
	}

	resp := make([]dto.AuditLogResponse, len(chain))
	for i, item := range chain {
		resp[i] = dto.AuditLogResponse{
			ID:           item.ID,
			EventID:      item.EventID,
			EventType:    item.EventType,
			AggregateID:  item.AggregateID,
			Payload:      item.Payload,
			Status:       item.Status,
			ErrorMessage: item.ErrorMessage,
			ProcessedAt:  item.ProcessedAt,
		}
	}

	return resp, nil
}

func (s *NotificationService) toIncidentResponse(inc *domain.Incident) *dto.IncidentResponse {
	if inc == nil {
		return nil
	}
	return &dto.IncidentResponse{
		UID:          inc.UID,
		PaymentUID:   inc.PaymentUID,
		UserUID:      inc.UserUID,
		IncidentType: inc.IncidentType,
		RiskScore:    inc.RiskScore,
		RiskLevel:    inc.RiskLevel,
		Status:       inc.Status,
		Details:      inc.Details,
		CreatedAt:    inc.CreatedAt,
		UpdatedAt:    inc.UpdatedAt,
	}
}

// worker фоновая обработка очереди исходящих уведомлений
func (s *NotificationService) worker() {
	defer s.workerWg.Done()
	for {
		select {
		case <-s.workerCtx.Done():
			// Обработка оставшихся сообщений при завершении
			for {
				select {
				case n, ok := <-s.sendQueue:
					if !ok {
						return
					}
					s.processSend(n)
				default:
					return
				}
			}
		case n, ok := <-s.sendQueue:
			if !ok {
				return
			}
			s.processSend(n)
		}
	}
}

// processSend отправляет уведомление через sender и обновляет статус в БД
func (s *NotificationService) processSend(n *domain.Notification) {
	if s.sender == nil {
		return
	}

	// Если у получателя не указан валидный email-адрес, рассылку не производим
	if !strings.Contains(n.Recipient, "@") {
		s.log.Debug("пропуск отправки email: у получателя не указан email-адрес",
			slog.String("uid", n.UID.String()),
			slog.String("recipient", n.Recipient),
		)
		return
	}

	sendCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	sentAt := time.Now().UTC()
	err := s.sender.Send(sendCtx, sender.Message{
		To:          n.Recipient,
		Subject:     n.Subject,
		Body:        n.Content,
		ContentType: "text/html",
	})
	if err != nil {
		s.log.Error("ошибка асинхронной отправки уведомления",
			slog.String("uid", n.UID.String()),
			slog.String("error", err.Error()),
		)
		if updateErr := s.notifications.MarkFailed(context.Background(), n.ID, err.Error()); updateErr != nil {
			s.log.Error("ошибка фиксации статуса FAILED в БД", slog.String("error", updateErr.Error()))
		}
		return
	}

	if updateErr := s.notifications.MarkSent(context.Background(), n.ID, sentAt); updateErr != nil {
		s.log.Error("ошибка фиксации статуса SENT в БД", slog.String("error", updateErr.Error()))
		return
	}

	s.log.Info("уведомление успешно отправлено (SENT)",
		slog.String("uid", n.UID.String()),
		slog.String("status", "SENT"),
		slog.String("channel", n.Channel),
		slog.String("recipient", n.Recipient),
	)
}

// resolveRecipient определяет email получателя через gRPC запрос в UserService
func (s *NotificationService) resolveRecipient(ctx context.Context, userUID uuid.UUID, explicitEmail string) string {
	if explicitEmail != "" {
		return explicitEmail
	}
	if s.users != nil && userUID != uuid.Nil {
		email, err := s.users.GetUserEmail(ctx, userUID)
		if err != nil {
			if s.log != nil {
				s.log.Warn("не удалось получить email пользователя по gRPC из UserService",
					slog.String("user_uid", userUID.String()),
					slog.String("error", err.Error()),
				)
			}
		} else if email != "" {
			return email
		}
	}
	return userUID.String()
}

// dispatchAsync помещает уведомление в очередь асинхронной отправки
func (s *NotificationService) dispatchAsync(n *domain.Notification) {
	if n == nil {
		return
	}
	select {
	case s.sendQueue <- n:
	default:
		s.log.Warn("очередь отправки переполнена, запуск отправки в отдельной горутине",
			slog.String("uid", n.UID.String()),
		)
		go s.processSend(n)
	}
}

// Close корректно останавливает воркер и дожидается отправки оставшихся сообщений
func (s *NotificationService) Close() error {
	s.workerCancel()
	close(s.sendQueue)
	s.workerWg.Wait()
	return nil
}
