-- Выполнить один раз перед установкой новой версии сайта в базе справочника.
-- NULL означает, что сотрудник использует номер подразделения.
BEGIN;
SET LOCAL lock_timeout = '5s';
ALTER TABLE employees ADD COLUMN IF NOT EXISTS external_phone text;
COMMIT;
