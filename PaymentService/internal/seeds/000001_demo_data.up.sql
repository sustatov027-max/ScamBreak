-- ==============================================================================
-- PaymentDb Seed: Исторические платежи пользователя sustatov027@gmail.com
-- Сумма 6 платежей = 15000.00 RUB, среднее = 2500.00 RUB, максимум = 4500.00 RUB
-- ==============================================================================
BEGIN;

INSERT INTO payment (
    uid, user_uid, external_id, idempotency_key, source,
    amount, currency, operation_type, operation_time,
    device_uid, ip_address, status, risk_score, risk_level, analyzed_at, created_at
)
VALUES
    (
        'a0000000-0000-4000-8000-000000000001',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-01',
        'web',
        1500.00,
        'RUB',
        'PURCHASE',
        now() - interval '5 days',
        'seed-iphone-ivan-01',
        '95.165.10.25'::inet,
        'APPROVED',
        0,
        'LOW',
        now() - interval '5 days' + interval '1 second',
        now() - interval '5 days'
    ),
    (
        'a0000000-0000-4000-8000-000000000002',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-02',
        'web',
        2000.00,
        'RUB',
        'PURCHASE',
        now() - interval '4 days',
        'seed-iphone-ivan-01',
        '95.165.10.25'::inet,
        'APPROVED',
        0,
        'LOW',
        now() - interval '4 days' + interval '1 second',
        now() - interval '4 days'
    ),
    (
        'a0000000-0000-4000-8000-000000000003',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-03',
        'web',
        3500.00,
        'RUB',
        'TRANSFER',
        now() - interval '3 days',
        'seed-unknown-tablet-03',
        '77.88.55.80'::inet,
        'REVIEW',
        35,
        'MEDIUM',
        now() - interval '3 days' + interval '1 second',
        now() - interval '3 days'
    ),
    (
        'a0000000-0000-4000-8000-000000000004',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-04',
        'web',
        2500.00,
        'RUB',
        'PURCHASE',
        now() - interval '2 days',
        'seed-macbook-ivan-02',
        '95.165.10.25'::inet,
        'APPROVED',
        0,
        'LOW',
        now() - interval '2 days' + interval '1 second',
        now() - interval '2 days'
    ),
    (
        'a0000000-0000-4000-8000-000000000005',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-05',
        'web',
        4500.00,
        'RUB',
        'PURCHASE',
        now() - interval '1 day',
        'seed-macbook-ivan-02',
        '95.165.10.25'::inet,
        'APPROVED',
        0,
        'LOW',
        now() - interval '1 day' + interval '1 second',
        now() - interval '1 day'
    ),
    (
        'a0000000-0000-4000-8000-000000000006',
        'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
        NULL,
        'seed-pay-06',
        'web',
        1000.00,
        'RUB',
        'PURCHASE',
        now() - interval '12 hours',
        'seed-iphone-ivan-01',
        '95.165.10.25'::inet,
        'APPROVED',
        0,
        'LOW',
        now() - interval '12 hours' + interval '1 second',
        now() - interval '12 hours'
    )
ON CONFLICT (uid) DO NOTHING;

-- История изменения статусов для сидированных платежей
INSERT INTO payment_status_history (payment_id, old_status, new_status, changed_at, reason)
SELECT
    p.id,
    'PENDING',
    p.status,
    COALESCE(p.analyzed_at, p.created_at),
    CASE
        WHEN p.status = 'APPROVED' THEN 'Одобрено антифрод-системой (риск: LOW, баллов: 0)'
        WHEN p.status = 'REVIEW'   THEN 'Передано на ручную проверку (риск: MEDIUM, баллов: 35)'
        ELSE 'Обновлено по результатам анализа'
    END
FROM payment p
WHERE p.idempotency_key LIKE 'seed-pay-%'
AND NOT EXISTS (
    SELECT 1 FROM payment_status_history h WHERE h.payment_id = p.id
);

COMMIT;
