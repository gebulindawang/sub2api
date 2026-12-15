SET LOCAL lock_timeout = '5s';

ALTER TABLE users
    ADD COLUMN IF NOT EXISTS acquisition_source VARCHAR(16),
    ADD COLUMN IF NOT EXISTS acquisition_medium VARCHAR(16),
    ADD COLUMN IF NOT EXISTS acquisition_campaign VARCHAR(32),
    ADD COLUMN IF NOT EXISTS acquisition_content VARCHAR(16),
    ADD COLUMN IF NOT EXISTS acquisition_first_seen_at TIMESTAMPTZ;

COMMENT ON COLUMN users.acquisition_source IS 'Validated first-touch traffic source; NULL means unknown';
COMMENT ON COLUMN users.acquisition_medium IS 'Validated first-touch traffic medium; NULL means unknown';
COMMENT ON COLUMN users.acquisition_campaign IS 'Validated first-touch campaign key; NULL means unknown';
COMMENT ON COLUMN users.acquisition_content IS 'profile, pinned, or unmarked; NULL means unknown';
COMMENT ON COLUMN users.acquisition_first_seen_at IS 'Server-issued first qualifying visit time; expires per configured acquisition window';
