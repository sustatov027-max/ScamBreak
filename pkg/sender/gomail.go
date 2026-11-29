package sender

import (
	"context"
	"fmt"
	"strings"

	"github.com/wneessen/go-mail"
)

// GoMailConfig конфигурация для подключения к SMTP серверу
type GoMailConfig struct {
	Host     string
	Port     int
	Username string
	Password string
	From     string
	UseTLS   bool
	UseSSL   bool
}

// GoMailSender реализует интерфейс Sender с использованием библиотеки github.com/wneessen/go-mail
type GoMailSender struct {
	client *mail.Client
	from   string
}

// NewGoMailSender создает экземпляр GoMailSender
func NewGoMailSender(cfg GoMailConfig) (*GoMailSender, error) {
	if cfg.Host == "" {
		cfg.Host = "localhost"
	}
	if cfg.Port <= 0 {
		cfg.Port = 465
	}
	if cfg.From == "" {
		cfg.From = cfg.Username
		if cfg.From == "" {
			cfg.From = "no-reply@scambreak.local"
		}
	}

	opts := []mail.Option{
		mail.WithPort(cfg.Port),
	}

	if cfg.Port == 465 || cfg.UseSSL {
		opts = append(opts, mail.WithSSL())
	} else if !cfg.UseTLS {
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	} else {
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory))
	}

	if cfg.Username != "" {
		opts = append(opts,
			mail.WithSMTPAuth(mail.SMTPAuthPlain),
			mail.WithUsername(cfg.Username),
			mail.WithPassword(cfg.Password),
		)
	}

	client, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return nil, fmt.Errorf("ошибка инициализации go-mail клиента: %w", err)
	}

	return &GoMailSender{
		client: client,
		from:   cfg.From,
	}, nil
}

// Send формирует почтовое сообщение и отправляет его через SMTP
func (s *GoMailSender) Send(ctx context.Context, msg Message) error {
	m := mail.NewMsg()
	if err := m.From(s.from); err != nil {
		return fmt.Errorf("некорректный адрес отправителя %q: %w", s.from, err)
	}

	recipients := strings.Split(msg.To, ",")
	toAddrs := make([]string, 0, len(recipients))
	for _, r := range recipients {
		trimmed := strings.TrimSpace(r)
		if trimmed != "" {
			toAddrs = append(toAddrs, trimmed)
		}
	}
	if len(toAddrs) == 0 {
		return fmt.Errorf("пустой адрес получателя")
	}

	if err := m.To(toAddrs...); err != nil {
		return fmt.Errorf("некорректный адрес получателя: %w", err)
	}

	m.Subject(msg.Subject)

	contentType := mail.TypeTextHTML
	if strings.EqualFold(msg.ContentType, "text/plain") {
		contentType = mail.TypeTextPlain
	}
	m.SetBodyString(contentType, msg.Body)

	if err := s.client.DialAndSendWithContext(ctx, m); err != nil {
		return fmt.Errorf("ошибка отправки email через SMTP: %w", err)
	}

	return nil
}
