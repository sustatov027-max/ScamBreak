-- ==============================================================================
-- NotificationDb Seed: Демонстрационный инцидент, уведомления и журнал аудита
-- ==============================================================================
BEGIN;

-- 1. Инцидент по подозрительному платежу #3 (REVIEW)
INSERT INTO incident (
    uid, payment_uid, user_uid, incident_type, risk_score, risk_level, status, details, created_at, updated_at
)
VALUES (
    'b0000000-0000-4000-8000-000000000001',
    'a0000000-0000-4000-8000-000000000003',
    'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
    'NEW_DEVICE',
    35,
    'Medium',
    'OPEN',
    '{"amount": 3500, "currency": "RUB", "triggered_rules": ["NEW_DEVICE", "NETWORK_ANOMALY", "UNUSUAL_TIME"]}'::jsonb,
    now() - interval '3 days',
    now() - interval '3 days'
)
ON CONFLICT (uid) DO NOTHING;

-- 2. Уведомления пользователя sustatov027@gmail.com
INSERT INTO notification (
    uid, incident_id, user_uid, payment_uid, channel, recipient, subject, content, status, sent_at, created_at
)
SELECT
    'c0000000-0000-4000-8000-000000000001',
    i.id,
    'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
    'a0000000-0000-4000-8000-000000000003',
    'EMAIL',
    'sustatov027@gmail.com',
    'ScamBreak: Внимание, подозрительная активность по платежу a0000000',
    'Обнаружен инцидент NEW_DEVICE (уровень риска: Medium, скоринг: 35). Платёж на сумму 3500.00 RUB передан на проверку.',
    'SENT',
    now() - interval '3 days' + interval '2 seconds',
    now() - interval '3 days' + interval '1 second'
FROM incident i
WHERE i.uid = 'b0000000-0000-4000-8000-000000000001'
ON CONFLICT (uid) DO NOTHING;

INSERT INTO notification (
    uid, incident_id, user_uid, payment_uid, channel, recipient, subject, content, status, sent_at, created_at
)
VALUES (
    'c0000000-0000-4000-8000-000000000002',
    NULL,
    'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
    'a0000000-0000-4000-8000-000000000006',
    'EMAIL',
    'sustatov027@gmail.com',
    'ScamBreak: Обновление статуса платежа a0000000',
    'Платёж a0000000-0000-4000-8000-000000000006 на сумму 1000.00 RUB успешно одобрен (статус: APPROVED).',
    'READ',
    now() - interval '12 hours' + interval '2 seconds',
    now() - interval '12 hours' + interval '1 second'
)
ON CONFLICT (uid) DO NOTHING;

-- 3. Полная цепочка аудита для платежа #3 (для проверки GET /api/admin/audit/:paymentUid)
INSERT INTO audit_log (event_id, event_type, aggregate_id, payload, status, processed_at)
VALUES
    (
        'd0000000-0000-4000-8000-000000000001',
        'payment.created',
        'a0000000-0000-4000-8000-000000000003',
        '{"event_id": "d0000000-0000-4000-8000-000000000001", "payment_uid": "a0000000-0000-4000-8000-000000000003", "user_uid": "ed110bf3-35e3-45f4-8a24-a5bc882a0df2", "amount": 3500.00, "currency": "RUB"}'::jsonb,
        'SUCCESS',
        now() - interval '3 days'
    ),
    (
        'd0000000-0000-4000-8000-000000000002',
        'fraud.analysis.completed',
        'a0000000-0000-4000-8000-000000000003',
        '{"event_id": "d0000000-0000-4000-8000-000000000002", "payment_uid": "a0000000-0000-4000-8000-000000000003", "risk_score": 35, "risk_level": "Medium", "decision": "review"}'::jsonb,
        'SUCCESS',
        now() - interval '3 days' + interval '1 second'
    ),
    (
        'd0000000-0000-4000-8000-000000000003',
        'fraud.suspicious.detected',
        'a0000000-0000-4000-8000-000000000003',
        '{"event_id": "d0000000-0000-4000-8000-000000000003", "payment_uid": "a0000000-0000-4000-8000-000000000003", "incident_type": "NEW_DEVICE", "risk_score": 35}'::jsonb,
        'SUCCESS',
        now() - interval '3 days' + interval '2 seconds'
    ),
    (
        'd0000000-0000-4000-8000-000000000004',
        'payment.status-changed',
        'a0000000-0000-4000-8000-000000000003',
        '{"event_id": "d0000000-0000-4000-8000-000000000004", "payment_uid": "a0000000-0000-4000-8000-000000000003", "old_status": "PENDING", "new_status": "REVIEW"}'::jsonb,
        'SUCCESS',
        now() - interval '3 days' + interval '3 seconds'
    )
ON CONFLICT (event_id) DO NOTHING;

COMMIT;
