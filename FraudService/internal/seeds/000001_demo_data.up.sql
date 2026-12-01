-- ==============================================================================
-- FraudDb Seed: Оценки риска и сработавшие правила для исторических платежей
-- ==============================================================================
BEGIN;

-- 1. Вставка оценок риска
INSERT INTO risk_assessment (payment_uid, user_uid, risk_score, risk_level, decision, analyzed_at, duration_ms)
VALUES
    ('a0000000-0000-4000-8000-000000000001', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 0,  'Low',    'approved', now() - interval '5 days',  18),
    ('a0000000-0000-4000-8000-000000000002', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 0,  'Low',    'approved', now() - interval '4 days',  14),
    ('a0000000-0000-4000-8000-000000000003', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 35, 'Medium', 'review',   now() - interval '3 days',  42),
    ('a0000000-0000-4000-8000-000000000004', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 0,  'Low',    'approved', now() - interval '2 days',  15),
    ('a0000000-0000-4000-8000-000000000005', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 0,  'Low',    'approved', now() - interval '1 day',   16),
    ('a0000000-0000-4000-8000-000000000006', 'ed110bf3-35e3-45f4-8a24-a5bc882a0df2', 0,  'Low',    'approved', now() - interval '12 hours', 12)
ON CONFLICT (payment_uid) DO NOTHING;

-- 2. Вставка сработавших правил для подозрительного платежа #3 (NEW_DEVICE +15, NETWORK_ANOMALY +10, UNUSUAL_TIME +10 = 35)
INSERT INTO triggered_rule (assessment_id, rule_id, payment_uid, user_uid, score_delta, details)
SELECT
    ra.id,
    rr.id,
    ra.payment_uid,
    ra.user_uid,
    t.score_delta,
    t.details
FROM risk_assessment ra
CROSS JOIN (
    VALUES
        ('NEW_DEVICE',      15, 'использование ранее неизвестного устройства: seed-unknown-tablet-03'),
        ('NETWORK_ANOMALY', 10, 'операция из неизвестной сети (77.88.55.80), но страна совпадает (RU)'),
        ('UNUSUAL_TIME',    10, 'время операции (03:00) вне привычных часов пользователя (08:00 - 22:00)')
) AS t(rule_code, score_delta, details)
JOIN risk_rule rr ON rr.code = t.rule_code
WHERE ra.payment_uid = 'a0000000-0000-4000-8000-000000000003'::uuid
AND NOT EXISTS (
    SELECT 1 FROM triggered_rule tr WHERE tr.assessment_id = ra.id
);

COMMIT;
