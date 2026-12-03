# ScamBreak — Серверная система выявления мошеннических транзакций в онлайн-платежах

![Go Version](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-16-336791?logo=postgresql&logoColor=white)
![Apache Kafka](https://img.shields.io/badge/Apache%20Kafka-3.8-231F20?logo=apachekafka&logoColor=white)
![Redis](https://img.shields.io/badge/Redis-7-DC382D?logo=redis&logoColor=white)
![gRPC](https://img.shields.io/badge/gRPC-Protobuf%20v3-244c5a?logo=grpc&logoColor=white)
![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)

> Распределённый микросервисный бэкенд для автоматизированного скоринга онлайн-платежей в реальном времени, фиксации инцидентов безопасности, ведения неизменяемого аудита и асинхронного уведомления пользователей.

---

## Содержание

- [Назначение и акторы системы](#назначение-и-акторы-системы)
- [Архитектура и технологический стек](#архитектура-и-технологический-стек)
- [Движок антифрода и правила скоринга](#движок-антифрода-и-правила-скоринга)
- [Структура проекта](#структура-проекта)
- [Быстрый старт](#быстрый-старт)
  - [Предварительные требования](#предварительные-требования)
  - [Конфигурация и RSA-ключи](#конфигурация-и-rsa-ключи)
  - [Запуск в Docker Compose](#запуск-в-docker-compose)
  - [Миграции, сиды и локальный запуск](#миграции-сиды-и-локальный-запуск)
- [API и межсервисные контракты](#api-и-межсервисные-контракты)
- [Мониторинг инфраструктуры](#мониторинг-инфраструктуры)
- [Документация проекта](#документация-проекта)

---

## Назначение и акторы системы

**ScamBreak** автоматизирует первичную проверку платёжных операций на основе транзакционных, поведенческих и сетевых признаков, разделяя обработку на быстрый синхронный контур приёма платежа и асинхронный контур скоринга и реагирования.

В системе выделены три основных актора:
- **Пользователь системы** — регистрируется, управляет профилем и доверенными устройствами, инициирует платежи, отслеживает их статус и получает уведомления о подозрительной активности.
- **Администратор** — просматривает подозрительные операции, инциденты безопасности (с фильтрацией по пользователю, периоду, уровню риска и статусу), цепочку аудита событий и агрегированную статистику.
- **Внешняя платёжная система** — передаёт платёжные операции на серверную проверку через защищённый HTTP API.

---

## Архитектура и технологический стек

Серверная часть построена по микросервисной архитектуре с паттерном **Database per Service** и объединена в единое рабочее пространство Go (`go.work`):

| Сервис | Порты | База данных | Зона ответственности |
| :--- | :--- | :--- | :--- |
| **UserService** | HTTP `:8081`<br>gRPC `:50051` | `user_db` (`:5431`) | Регистрация, аутентификация (`JWT RS256`), профиль риска, доверенные устройства и сети, gRPC-сервер `UserProfile` |
| **PaymentService** | HTTP `:8082` | `payment_db` (`:5433`) | Приём платежей, проверка `Idempotency-Key`, валидация пользователя по gRPC, история статусов и статистика |
| **FraudService** | HTTP `:8083` | `fraud_db` (`:5434`) + `Redis` | Потоковый скоринг по 8 правилам, счётчики частоты операций (`Sliding Window`), вынесение вердикта |
| **NotificationService** | HTTP `:8084` | `notification_db` (`:5435`) | Инциденты безопасности, SMTP-рассылка (`go-mail`), сквозной `audit_log` всех событий Kafka |

### Ключевые технологии
- **Язык и веб-фреймворк:** Go 1.26, Gin, `pgx/v5` (`pgxpool`), `golang-migrate`, `log/slog`.
- **Хранилища данных:** PostgreSQL 16 (4 изолированные БД), Redis 7 (`Sorted Sets` для velocity-проверок, кеш профилей, ключи дедупликации).
- **Межсервисное взаимодействие:**
  - **Синхронное:** `gRPC` (Protocol Buffers v3) — методы `CheckUser`, `GetRiskProfile`, `GetUserContact`.
  - **Асинхронное:** `Apache Kafka 3.8` (KRaft) — топики `payment.created`, `fraud.analysis.completed`, `fraud.suspicious.detected`, `payment.status-changed`.
- **Безопасность:** JWT с асимметричной подписью `RS256` (RSA-2048), Token Bucket Rate Limiting (`pkg/ratelimit`), идемпотентность на уровне HTTP (`Idempotency-Key`) и Kafka-консьюмеров.

---

## Движок антифрода и правила скоринга

`FraudService` оценивает каждую транзакцию по шкале от `0` до `100` баллов на основе 8 правил:

| Код правила | Вес | Описание проверки |
| :--- | :---: | :--- |
| `AMOUNT_ANOMALY` | 25 | Превышение средней (≥ 3×) или максимальной суммы платежей пользователя |
| `VELOCITY` | 20 | Превышение лимита частоты операций за 1 минуту / 1 час (Redis) |
| `PAYMENT_SEQUENCE` | 15 | Серия последовательных платежей с возрастающей суммой |
| `NETWORK_ANOMALY` | 15 | Неизвестный IP-адрес или несоответствие страны профиля |
| `NEW_DEVICE` | 10 | Использование нового, ранее не встречавшегося `device_uid` |
| `UNUSUAL_TIME` | 10 | Операция вне привычного часового интервала активности |
| `BEHAVIOR_DEVIATION` | 10 | Статистическое отклонение параметров от профиля поведения |
| `ACTIVITY_CHANGE` | 10 | Резкий всплеск активности после длительного перерыва |

**Градация решений:**
- `0–29` (**LOW**) → `approved` (платёж одобрен)
- `30–59` (**MEDIUM**) → `review` (требуется проверка, создаётся инцидент)
- `60–84` (**HIGH**) → `blocked` (блокировка, инцидент и уведомление)
- `85–100` (**CRITICAL**) → `blocked` (немедленная блокировка, критический инцидент и срочное уведомление)

---

## Структура проекта

```text
ScamBreak/
├── UserService/            # Микросервис пользователей, профилей и gRPC UserProfile
├── PaymentService/         # Микросервис приёма и учёта платежей
├── FraudService/           # Микросервис потокового антифрод-анализа
├── NotificationService/    # Микросервис инцидентов, уведомлений (SMTP) и аудита
├── pkg/                    # Общие пакеты (api/proto, auth, config, logger, ratelimit, sender, shutdown)
├── certs/                  # Ключи RSA (jwt_private.pem, jwt_public.pem)
├── Documentation/          # Техническая документация и диаграммы проектирования (draw.io)
├── docker-compose.yml      # Оркестрация БД, Redis, Kafka, UI-инструментов и всех 4 сервисов
├── go.work                 # Go multi-module workspace
├── Makefile                # Сборка, миграции, сиды, генерация ключей и proto
└── .env.example            # Шаблон единой конфигурации окружения
```

---

## Быстрый старт

### Предварительные требования
- [Go 1.26+](https://go.dev/dl/)
- [Docker & Docker Compose](https://www.docker.com/)
- [golang-migrate CLI](https://github.com/golang-migrate/migrate) (для применения миграций)
- `psql` и `make` (для управления миграциями и сидами через `Makefile`)

### Конфигурация и RSA-ключи

1. Создайте файл конфигурации `.env` на основе шаблона:
   ```bash
   cp .env.example .env
   ```
   При необходимости заполните параметры SMTP (`NOTIFICATION_SMTP_*`) для отправки реальных email-уведомлений.

2. Сгенерируйте пару RSA-ключей (2048 бит) для подписи и проверки JWT:
   ```bash
   make generate-keys
   ```

| Переменная | Назначение | Значение по умолчанию |
| :--- | :--- | :--- |
| `APP_ENV` | Режим запуска (`development` / `production`) | `development` |
| `LOG_FORMAT` | Формат логов `slog` (`text` / `json`) | `text` |
| `KAFKA_BROKERS` | Адрес брокера Kafka | `localhost:9092` (в Docker: `kafka:29092`) |
| `JWT_PUBLIC_KEY_PATH` | Путь к открытому ключу RSA | `certs/jwt_public.pem` |
| `USER_JWT_PRIVATE_KEY_PATH` | Путь к закрытому ключу RSA | `certs/jwt_private.pem` |

### Запуск в Docker Compose

Сборка и запуск всей инфраструктуры и всех 4 микросервисов одной командой:

```bash
docker compose up -d --build
```

Контейнер `kafka-init-topics` автоматически создаст 4 топика Kafka (`payment.created`, `fraud.analysis.completed`, `fraud.suspicious.detected`, `payment.status-changed`).

### Миграции, сиды и локальный запуск

1. **Применить SQL-миграции ко всем 4 базам данных:**
   ```bash
   make migrate-up
   ```
   *(Откат: `make migrate-down`)*

2. **Применить демонстрационные данные (сиды) для тестирования:**
   ```bash
   make seed-up
   ```
   *(Откат сидов и очистка ключей Redis: `make seed-down`)*

3. **Локальная сборка или запуск без контейнеризации сервисов:**
   ```bash
   make build
   # или запуск отдельных сервисов:
   go run ./UserService/cmd/service
   go run ./PaymentService/cmd/service
   go run ./FraudService/cmd/service
   go run ./NotificationService/cmd/service
   ```

---

## API и межсервисные контракты

Краткий перечень основных HTTP-маршрутов (подробные схемы запросов, ответов и кодов ошибок приведены в [Documentation/Документация_проекта.md](Documentation/Документация_проекта.md)):

| Сервис | Метод и маршрут | Роль | Описание |
| :--- | :--- | :--- | :--- |
| **UserService** | `POST /api/auth/register` | Публичный | Регистрация пользователя |
| **UserService** | `POST /api/auth/login` | Публичный | Вход и получение JWT (`RS256`) |
| **UserService** | `GET, PUT /api/profile/me` | `User`, `Admin` | Просмотр и редактирование профиля |
| **UserService** | `GET, POST /api/profile/devices` | `User` | Управление доверенными устройствами |
| **PaymentService** | `POST /api/payments` | `User` | Создание платежа (требуется `Idempotency-Key`) |
| **PaymentService** | `POST /api/external/payments` | `ExternalSystem` | Создание платежа от внешней платёжной системы |
| **PaymentService** | `GET /api/payments/:uid` | `User` | Получение данных платежа пользователя |
| **PaymentService** | `GET /api/admin/payments/stats` | `Admin` | Агрегированная статистика платежей |
| **FraudService** | `GET /api/admin/assessments` | `Admin` | Список оценок риска с фильтрацией |
| **FraudService** | `GET /api/admin/rules` | `Admin` | Конфигурация 8 правил антифрода |
| **NotificationService** | `GET /api/notifications` | `User`, `Admin` | Уведомления текущего пользователя |
| **NotificationService** | `GET /api/admin/incidents` | `Admin` | Инциденты безопасности |
| **NotificationService** | `GET /api/admin/audit/:paymentUid` | `Admin` | Полная цепочка событий из `audit_log` |

---

## Мониторинг инфраструктуры

При запущенном `docker compose` доступны веб-интерфейсы для визуальной инспекции событий и кеша:
- **Kafka UI:** [http://localhost:8080](http://localhost:8080) — просмотр топиков, сообщений и consumer groups.
- **RedisInsight:** [http://localhost:5540](http://localhost:5540) — просмотр ключей `velocity:*`, `profile:*` и `processed:*`.

---


## Документация проекта

- [Documentation/Документация_проекта.md](Documentation/Документация_проекта.md) — полная архитектурная и техническая документация, спецификация HTTP API, gRPC, Kafka и моделей баз данных.
- [Documentation/Проектирование_ScamBreak.drawio](Documentation/Проектирование_ScamBreak.drawio) — диаграммы компонентов, баз данных и сценариев взаимодействия микросервисов (draw.io).
