-- ==============================================================================
-- NotificationDb: Rollback Schema
-- ==============================================================================

-- Удаление таблиц в обратном порядке внешних ключей
DROP TABLE IF EXISTS notification CASCADE;
DROP TABLE IF EXISTS incident CASCADE;
DROP TABLE IF EXISTS audit_log CASCADE;
