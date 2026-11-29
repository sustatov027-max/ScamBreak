package main

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/sustatov027-max/ScamBreak/pkg/config"
	"github.com/sustatov027-max/ScamBreak/pkg/sender"
)

func main() {
	cfg := config.MustLoadService(config.ServiceNotification)

	recipient := "vanya.sustatov@mail.ru"
	if len(os.Args) > 1 {
		recipient = os.Args[1]
	}

	fmt.Printf("ScamBreak: Отправка тестового email\n")
	fmt.Printf("Получатель: %s\n", recipient)
	fmt.Printf("Параметры SMTP: Host=%s, Port=%d, User=%s, From=%s, SSL=%v\n\n",
		cfg.SMTP.Host, cfg.SMTP.Port, cfg.SMTP.Username, cfg.SMTP.From, cfg.SMTP.UseSSL,
	)

	if cfg.SMTP.Password == "" {
		fmt.Println("Внимание: NOTIFICATION_SMTP_PASSWORD не задан в файле .env!")
	}

	mailSender, err := sender.NewGoMailSender(sender.GoMailConfig{
		Host:     cfg.SMTP.Host,
		Port:     cfg.SMTP.Port,
		Username: cfg.SMTP.Username,
		Password: cfg.SMTP.Password,
		From:     cfg.SMTP.From,
		UseTLS:   cfg.SMTP.UseTLS,
		UseSSL:   cfg.SMTP.UseSSL,
	})
	if err != nil {
		fmt.Printf("Ошибка создания GoMailSender: %v\n", err)
		os.Exit(1)
	}

	msg := sender.Message{
		To:          recipient,
		Subject:     "ScamBreak: Тестовое уведомление безопасности",
		Body:        fmt.Sprintf("<h2>ScamBreak Notification Service</h2><p>Привет, Иван!</p><p>Тестовое письмо успешно отправлено через библиотеку <b>github.com/wneessen/go-mail</b> из пакета <code>pkg/sender</code>.</p><p>Время отправки: %s</p>", time.Now().Format(time.RFC1123)),
		ContentType: "text/html",
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	fmt.Println("Отправка сообщения через SMTP...")
	if err := mailSender.Send(ctx, msg); err != nil {
		fmt.Printf("\nОшибка отправки: %v\n", err)
		os.Exit(1)
	}

	fmt.Println("\nУСПЕХ! Письмо успешно отправлено и доставлено на:", recipient)
}
