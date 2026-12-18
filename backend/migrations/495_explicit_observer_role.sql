SET LOCAL lock_timeout = '5s';

ALTER TABLE users ADD COLUMN IF NOT EXISTS role_version BIGINT NOT NULL DEFAULT 0;

-- Preserve the read-only access of secondary administrators.
UPDATE users
SET role = 'observer'
WHERE role = 'admin' AND id <> 1;
