-- ==============================================================================
-- UserDb Seed Rollback: Откат демонстрационных данных для sustatov027@gmail.com
-- ==============================================================================
BEGIN;

-- 1. Удаляем доверенные устройства из сидов и тестовых демонстраций
DELETE FROM device
WHERE profile_id IN (
    SELECT p.id
    FROM user_profile p
    JOIN "user" u ON p.user_id = u.id
    WHERE u.email = 'sustatov027@gmail.com'
)
AND (device_uid LIKE 'seed-%' OR device_uid LIKE 'unknown-%');

-- 2. Удаляем известные сети пользователя
DELETE FROM known_network
WHERE profile_id IN (
    SELECT p.id
    FROM user_profile p
    JOIN "user" u ON p.user_id = u.id
    WHERE u.email = 'sustatov027@gmail.com'
)
AND ip_address IN ('95.165.10.25'::inet, '127.0.0.1'::inet, '185.220.101.45'::inet, '77.88.55.80'::inet, '8.8.8.8'::inet);

-- 3. Сбрасываем поведенческую статистику профиля к исходному состоянию (учётная запись сохраняется)
UPDATE user_profile
SET
    home_timezone   = 'UTC',
    payments_count  = 0,
    avg_amount      = 0.00,
    max_amount      = 0.00,
    last_payment_at = NULL,
    usual_hour_from = 0,
    usual_hour_to   = 23,
    updated_at      = now()
WHERE user_id IN (
    SELECT id FROM "user" WHERE email = 'sustatov027@gmail.com'
);

COMMIT;
