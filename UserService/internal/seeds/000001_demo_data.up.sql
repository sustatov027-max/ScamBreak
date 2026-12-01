-- ==============================================================================
-- UserDb Seed: Демонстрационные данные для пользователя sustatov027@gmail.com
-- ==============================================================================
BEGIN;

-- 1. Убеждаемся, что администратор по умолчанию существует
INSERT INTO "user" (uid, email, password_hash, role, is_active)
VALUES (
    '9d122bdd-5180-4c65-aa67-8c4076d4cc40',
    'admin@scambreak.com',
    '$argon2id$v=19$m=65536,t=1,p=4$gzXFbr/j/blR4sZqIgl0ag$CPFcxnwxxFOAy57DoUdM1menO3o2C69X0AjEHM6MZRI',
    'Admin',
    true
)
ON CONFLICT (email) DO NOTHING;

-- 2. Убеждаемся, что целевой пользователь sustatov027@gmail.com существует
INSERT INTO "user" (uid, email, password_hash, role, is_active)
VALUES (
    'ed110bf3-35e3-45f4-8a24-a5bc882a0df2',
    'sustatov027@gmail.com',
    '$argon2id$v=19$m=65536,t=1,p=4$hZ77RXW0EjNtaSR2U4bECQ$O7cw/3sEkCRZ18jj8HR0K2UFSOtx2QT99MhVu+2BRQY',
    'User',
    true
)
ON CONFLICT (email) DO NOTHING;

-- 3. Формируем базовый поведенческий профиль и историю активности (6 платежей, avg = 2500, max = 4500)
INSERT INTO user_profile (
    user_id, full_name, country_code, phone, home_timezone,
    payments_count, avg_amount, max_amount, last_payment_at,
    usual_hour_from, usual_hour_to, updated_at
)
SELECT
    u.id,
    'Сустатов Иван Евгеньевич',
    'RU',
    '+79991234567',
    'Europe/Moscow',
    6,
    2500.00,
    4500.00,
    now() - interval '12 hours',
    8,
    22,
    now()
FROM "user" u
WHERE u.email = 'sustatov027@gmail.com'
ON CONFLICT (user_id) DO UPDATE SET
    country_code    = 'RU',
    phone           = COALESCE(NULLIF(user_profile.phone, ''), '+79991234567'),
    home_timezone   = 'Europe/Moscow',
    payments_count  = 6,
    avg_amount      = 2500.00,
    max_amount      = 4500.00,
    last_payment_at = now() - interval '12 hours',
    usual_hour_from = 8,
    usual_hour_to   = 22,
    updated_at      = now();

-- 4. Доверенные устройства пользователя (для прохождения правила NEW_DEVICE на обычном платеже)
INSERT INTO device (profile_id, device_uid, device_type, user_agent, is_trusted, first_seen_at, last_seen_at)
SELECT
    p.id,
    d.device_uid,
    d.device_type,
    d.user_agent,
    true,
    now() - interval '5 days',
    now() - interval '12 hours'
FROM user_profile p
JOIN "user" u ON p.user_id = u.id
CROSS JOIN (
    VALUES
        ('seed-iphone-ivan-01', 'mobile', 'ScamBreak-iOS/1.0 (iPhone 15)'),
        ('seed-macbook-ivan-02', 'desktop', 'Mozilla/5.0 (Macintosh; Intel Mac OS X)')
) AS d(device_uid, device_type, user_agent)
WHERE u.email = 'sustatov027@gmail.com'
ON CONFLICT (profile_id, device_uid) DO UPDATE SET
    is_trusted   = true,
    last_seen_at = now() - interval '12 hours';

-- 5. Известные доверенные сети пользователя (для прохождения правила NETWORK_ANOMALY)
INSERT INTO known_network (profile_id, ip_address, country_code, first_seen_at, last_seen_at)
SELECT
    p.id,
    n.ip_address::inet,
    n.country_code,
    now() - interval '5 days',
    now() - interval '12 hours'
FROM user_profile p
JOIN "user" u ON p.user_id = u.id
CROSS JOIN (
    VALUES
        ('95.165.10.25', 'RU'),
        ('127.0.0.1', 'RU')
) AS n(ip_address, country_code)
WHERE u.email = 'sustatov027@gmail.com'
ON CONFLICT (profile_id, ip_address) DO UPDATE SET
    country_code = EXCLUDED.country_code,
    last_seen_at = now() - interval '12 hours';

COMMIT;
