-- 分站新增用户事件：保留精确注册时间，供概览按请求时区本地日归桶。
-- 既有 subsite_usage_daily.new_users 是历史按 UTC 日写入的汇总，保留原记录日，
-- 不迁移、不推测其本地日，由读查询与后续事件合并。
SET LOCAL lock_timeout = '5s';

CREATE TABLE IF NOT EXISTS subsite_new_user_events (
    id BIGSERIAL PRIMARY KEY,
    subsite_id BIGINT NOT NULL REFERENCES subsites(id) ON DELETE CASCADE,
    occurred_at TIMESTAMPTZ NOT NULL,
    delta BIGINT NOT NULL CHECK (delta <> 0),
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_subsite_new_user_events_subsite_occurred
    ON subsite_new_user_events (subsite_id, occurred_at);

-- Explicit grants for the non-superuser runtime role (matches 466_subsite_user_migrations_grants.sql)
-- using the active migration schema so signup event writes never fail with permission denied.
DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_catalog.pg_roles WHERE rolname = 'sub2api_app') THEN
        EXECUTE format('GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.subsite_new_user_events TO sub2api_app', current_schema());
        EXECUTE format('GRANT USAGE, SELECT ON SEQUENCE %I.subsite_new_user_events_id_seq TO sub2api_app', current_schema());
    END IF;
END
$$;
