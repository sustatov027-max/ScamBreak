-- ==============================================================================
-- NotificationDb: Initial Schema (incident, notification, audit_log)
-- ==============================================================================

-- 1. Таблица аудита событий и обеспечения идемпотентности (audit_log)
-- Каждое событие из Kafka фиксируется с уникальным event_id.
-- При попытке повторной вставки дубликат отклоняется ограничением UNIQUE.
CREATE TABLE IF NOT EXISTS audit_log (
    id             BIGSERIAL PRIMARY KEY,
    event_id       UUID NOT NULL,
    event_type     VARCHAR(64) NOT NULL,
    aggregate_id   UUID,
    payload        JSONB NOT NULL DEFAULT '{}'::jsonb,
    status         VARCHAR(16) NOT NULL DEFAULT 'SUCCESS',
    error_message  TEXT,
    processed_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT uq_audit_log_event_id UNIQUE (event_id)
);

-- Индексы для таблицы audit_log
CREATE UNIQUE INDEX IF NOT EXISTS idx_audit_log_event_id ON audit_log(event_id);
CREATE INDEX IF NOT EXISTS idx_audit_log_event_type ON audit_log(event_type);
CREATE INDEX IF NOT EXISTS idx_audit_log_aggregate_id ON audit_log(aggregate_id);
CREATE INDEX IF NOT EXISTS idx_audit_log_processed_at ON audit_log(processed_at);

-- 2. Таблица инцидентов безопасности (incident)
-- Фиксирует подозрительную активность, требующую внимания аналитиков или ручной проверки.
CREATE TABLE IF NOT EXISTS incident (
    id             BIGSERIAL PRIMARY KEY,
    uid            UUID NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    payment_uid    UUID NOT NULL,
    user_uid       UUID NOT NULL,
    incident_type  VARCHAR(64) NOT NULL,
    risk_score     SMALLINT NOT NULL CHECK (risk_score >= 0 AND risk_score <= 100),
    risk_level     VARCHAR(16) NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'OPEN',
    details        JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Индексы для таблицы incident
CREATE INDEX IF NOT EXISTS idx_incident_uid ON incident(uid);
CREATE INDEX IF NOT EXISTS idx_incident_payment_uid ON incident(payment_uid);
CREATE INDEX IF NOT EXISTS idx_incident_user_uid ON incident(user_uid);
CREATE INDEX IF NOT EXISTS idx_incident_status ON incident(status);
CREATE INDEX IF NOT EXISTS idx_incident_risk_level ON incident(risk_level);
CREATE INDEX IF NOT EXISTS idx_incident_created_at ON incident(created_at);

-- 3. Таблица уведомлений (notification)
-- Хранит отправленные и запланированные уведомления пользователям и администраторам.
CREATE TABLE IF NOT EXISTS notification (
    id             BIGSERIAL PRIMARY KEY,
    uid            UUID NOT NULL UNIQUE DEFAULT gen_random_uuid(),
    incident_id    BIGINT REFERENCES incident(id) ON DELETE SET NULL,
    user_uid       UUID NOT NULL,
    payment_uid    UUID,
    channel        VARCHAR(16) NOT NULL DEFAULT 'EMAIL',
    recipient      VARCHAR(128) NOT NULL,
    subject        VARCHAR(256),
    content        TEXT NOT NULL,
    status         VARCHAR(16) NOT NULL DEFAULT 'PENDING',
    error_message  TEXT,
    sent_at        TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Индексы для таблицы notification
CREATE INDEX IF NOT EXISTS idx_notification_uid ON notification(uid);
CREATE INDEX IF NOT EXISTS idx_notification_user_uid ON notification(user_uid);
CREATE INDEX IF NOT EXISTS idx_notification_payment_uid ON notification(payment_uid);
CREATE INDEX IF NOT EXISTS idx_notification_incident_id ON notification(incident_id);
CREATE INDEX IF NOT EXISTS idx_notification_status ON notification(status);
CREATE INDEX IF NOT EXISTS idx_notification_created_at ON notification(created_at);
