package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/client"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/consumer"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/handler"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/repository"
	"github.com/sustatov027-max/ScamBreak/NotificationService/internal/service"
	"github.com/sustatov027-max/ScamBreak/pkg/auth"
	"github.com/sustatov027-max/ScamBreak/pkg/config"
	"github.com/sustatov027-max/ScamBreak/pkg/logger"
	"github.com/sustatov027-max/ScamBreak/pkg/sender"
	"github.com/sustatov027-max/ScamBreak/pkg/shutdown"
)

func main() {
	if err := run(); err != nil {
		logger.Error("application terminated with error", logger.Err(err))
		os.Exit(1)
	}
}

func run() error {
	// Инициализация конфига
	cfg := config.MustLoadService(config.ServiceNotification)

	// Инициализация логгера
	log := logger.Init(cfg.Log)

	// Подключение пула соединений к PostgreSQL (NotificationDb)
	poolConfig, err := pgxpool.ParseConfig(cfg.DB.DSN())
	if err != nil {
		return fmt.Errorf("failed to parse db dsn: %w", err)
	}

	poolConfig.MaxConns = int32(cfg.DB.MaxOpenConns)
	poolConfig.MinConns = int32(cfg.DB.MaxIdleConns)
	poolConfig.MaxConnLifetime = cfg.DB.ConnMaxLifetime

	ctxInit, cancelInit := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelInit()

	pool, err := pgxpool.NewWithConfig(ctxInit, poolConfig)
	if err != nil {
		return fmt.Errorf("ошибка создания пула подключений к БД: %w", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctxInit); err != nil {
		log.Warn("предупреждение: база данных NotificationDb пока недоступна", slog.String("error", err.Error()))
	} else {
		log.Info("Соединение c PostgreSQL (notification_db) через pgxpool успешно!")
	}

	// Инициализация репозиториев
	auditRepo := repository.NewAuditLogRepository(pool)
	incidentRepo := repository.NewIncidentRepository(pool)
	notificationRepo := repository.NewNotificationRepository(pool)

	// Инициализация отправителя уведомлений (Sender)
	var notificationSender sender.Sender
	if cfg.SMTP.Host != "" && cfg.SMTP.Username != "" {
		goMailSender, err := sender.NewGoMailSender(sender.GoMailConfig{
			Host:     cfg.SMTP.Host,
			Port:     cfg.SMTP.Port,
			Username: cfg.SMTP.Username,
			Password: cfg.SMTP.Password,
			From:     cfg.SMTP.From,
			UseTLS:   cfg.SMTP.UseTLS,
			UseSSL:   cfg.SMTP.UseSSL,
		})
		if err != nil {
			log.Warn("предупреждение: ошибка инициализации GoMailSender, откат к InternalSender", slog.String("error", err.Error()))
			notificationSender = sender.NewInternalSender(log)
		} else {
			log.Info("GoMailSender (SMTP) успешно инициализирован", slog.String("host", cfg.SMTP.Host), slog.Int("port", cfg.SMTP.Port))
			notificationSender = goMailSender
		}
	} else {
		log.Info("SMTP не настроен в конфигурации, используется InternalSender (логирование)")
		notificationSender = sender.NewInternalSender(log)
	}

	// Подключение gRPC клиента UserService
	userClient, err := client.NewUserGRPCClient(cfg.GRPC.UserServiceURL, cfg.GRPC.Timeout)
	if err != nil {
		return fmt.Errorf("ошибка инициализации UserGRPCClient: %w", err)
	}

	// Инициализация сервисного слоя
	notificationService := service.NewNotificationService(pool, auditRepo, incidentRepo, notificationRepo, userClient, notificationSender, log)

	// Инициализация Kafka-консьюмеров
	paymentStatusConsumer := consumer.NewPaymentStatusConsumer(
		cfg.Kafka.Brokers,
		"notification-payment-status-group",
		notificationService,
		log,
	)

	suspiciousConsumer := consumer.NewSuspiciousActivityConsumer(
		cfg.Kafka.Brokers,
		"notification-suspicious-group",
		notificationService,
		log,
	)

	auditConsumer := consumer.NewAuditConsumer(
		cfg.Kafka.Brokers,
		"notification-audit-group",
		auditRepo,
		log,
	)

	// Запуск консьюмеров в фоновых горутинах
	consumerCtx, cancelConsumers := context.WithCancel(context.Background())
	defer cancelConsumers()

	go func() {
		if err := paymentStatusConsumer.Run(consumerCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("ошибка в работе PaymentStatusConsumer", logger.Err(err))
		}
	}()

	go func() {
		if err := suspiciousConsumer.Run(consumerCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("ошибка в работе SuspiciousActivityConsumer", logger.Err(err))
		}
	}()

	go func() {
		if err := auditConsumer.Run(consumerCtx); err != nil && !errors.Is(err, context.Canceled) {
			log.Error("ошибка в работе AuditConsumer", logger.Err(err))
		}
	}()

	// Инициализация Gin роутера
	router := gin.Default()

	// Системный эндпоинт проверки здоровья
	router.GET("/health", func(c *gin.Context) {
		ctxCheck, cancelCheck := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancelCheck()

		dbStatus := "connected"
		if err := pool.Ping(ctxCheck); err != nil {
			dbStatus = "unavailable: " + err.Error()
		}

		status := http.StatusOK
		overall := "ok"
		if dbStatus != "connected" {
			status = http.StatusServiceUnavailable
			overall = "degraded"
		}

		c.JSON(status, gin.H{
			"status":    overall,
			"service":   cfg.App.Name,
			"database":  dbStatus,
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
	})

	// Загрузка RSA открытого ключа для валидации JWT
	pubKey, err := auth.LoadRSAPublicKeyFromFile(cfg.JWT.PublicKeyPath)
	if err != nil {
		log.Warn("предупреждение: не удалось загрузить публичный RSA ключ, JWT-защита может быть ограничена", slog.String("error", err.Error()))
	} else {
		// Защищенная группа API (требует JWT)
		apiGroup := router.Group("/api")
		apiGroup.Use(auth.JWTMiddleware(pubKey))

		// Регистрация пользовательских маршрутов уведомлений
		notificationHandler := handler.NewNotificationHandler(notificationService)
		handler.RegisterNotificationRoutes(apiGroup, notificationHandler)

		// Административная группа (требует роль Admin)
		adminGroup := apiGroup.Group("/admin")
		adminGroup.Use(auth.RequireRole(auth.RoleAdmin))

		// Регистрация маршрутов администратора (инциденты, аудит)
		adminHandler := handler.NewAdminHandler(notificationService, notificationService)
		handler.RegisterAdminRoutes(adminGroup, adminHandler)
	}

	// Запуск HTTP-сервера
	srv := &http.Server{
		Addr:         cfg.Server.Addr(),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
		IdleTimeout:  cfg.Server.IdleTimeout,
	}

	go func() {
		log.Info("HTTP сервер NotificationService прослушивается по адресу", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("ошибка HTTP сервера", logger.Err(err))
		}
	}()

	// Graceful Shutdown в порядке LIFO
	sm := shutdown.New(cfg.Server.ShutdownTimeout)

	// Пул БД закрывается последним
	sm.Register("postgres-pool", func(_ context.Context) error {
		pool.Close()
		return nil
	})

	// Остановка воркера отправки уведомлений и закрытие gRPC клиента
	sm.Register("user-grpc-client", func(_ context.Context) error {
		return userClient.Close()
	})
	sm.Register("notification-service-worker", func(_ context.Context) error {
		return notificationService.Close()
	})

	// Остановка Kafka-консьюмеров
	sm.Register("audit-consumer", func(_ context.Context) error {
		return auditConsumer.Close()
	})

	sm.Register("suspicious-consumer", func(_ context.Context) error {
		cancelConsumers()
		return suspiciousConsumer.Close()
	})

	sm.Register("payment-status-consumer", func(_ context.Context) error {
		return paymentStatusConsumer.Close()
	})

	// Остановка HTTP-сервера (выполнится первой в LIFO)
	sm.RegisterServer(srv)

	// Ожидание сигналов завершения ОС
	if err := sm.Wait(); err != nil {
		return fmt.Errorf("ошибка graceful shutdown: %w", err)
	}
	log.Info("NotificationService корректно остановлен")

	return nil
}
