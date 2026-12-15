#!/usr/bin/env bash
set -euo pipefail

script_dir="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
repo_root="$(cd "${script_dir}/../.." && pwd)"
migration="${repo_root}/backend/migrations/490_user_acquisition_attribution.sql"
image="${POSTGRES_TEST_IMAGE:-postgres:17-alpine}"
container="mh-acquisition-migration-test-$$"

cleanup() {
  docker rm -f "${container}" >/dev/null 2>&1 || true
}
trap cleanup EXIT

docker run --rm -d \
  --name "${container}" \
  -e POSTGRES_PASSWORD=test \
  -e POSTGRES_DB=migration_test \
  "${image}" >/dev/null

for _ in $(seq 1 60); do
  if docker exec "${container}" pg_isready -U postgres -d migration_test >/dev/null 2>&1; then
    break
  fi
  sleep 1
done
docker exec "${container}" pg_isready -U postgres -d migration_test >/dev/null

docker exec -i "${container}" \
  psql -X -q -v ON_ERROR_STOP=1 -U postgres -d migration_test <<'SQL'
CREATE TABLE users (
    id bigint PRIMARY KEY,
    email varchar(255) NOT NULL,
    created_at timestamptz NOT NULL
);

INSERT INTO users (id, email, created_at)
VALUES (1, 'legacy@example.test', '2026-11-01 00:00:00+08');
SQL

for _ in 1 2; do
  docker exec -i "${container}" \
    psql -X -q -1 -v ON_ERROR_STOP=1 -U postgres -d migration_test \
    < "${migration}"
done

docker exec -i "${container}" \
  psql -X -q -v ON_ERROR_STOP=1 -U postgres -d migration_test <<'SQL'
INSERT INTO users (id, email, created_at)
VALUES (2, 'old-binary@example.test', '2026-12-01 00:00:00+08');

INSERT INTO users (
    id, email, created_at, acquisition_source, acquisition_medium,
    acquisition_campaign, acquisition_content, acquisition_first_seen_at
) VALUES (
    3, 'new-binary@example.test', '2026-12-02 00:00:00+08',
    'x', 'social', 'menghuan_202612', 'pinned',
    '2026-12-01 23:00:00+08'
);

DO $$
DECLARE
    added_columns integer;
    nullable_columns integer;
    legacy_unknown integer;
    column_comments integer;
    new_rows integer;
BEGIN
    SELECT count(*),
           count(*) FILTER (WHERE is_nullable = 'YES')
    INTO added_columns, nullable_columns
    FROM information_schema.columns
    WHERE table_schema = 'public'
      AND table_name = 'users'
      AND column_name IN (
          'acquisition_source',
          'acquisition_medium',
          'acquisition_campaign',
          'acquisition_content',
          'acquisition_first_seen_at'
      );

    IF added_columns <> 5 OR nullable_columns <> 5 THEN
        RAISE EXCEPTION 'expected 5 nullable acquisition columns, got % / %', added_columns, nullable_columns;
    END IF;

    SELECT count(*)
    INTO legacy_unknown
    FROM users
    WHERE id = 1
      AND acquisition_source IS NULL
      AND acquisition_medium IS NULL
      AND acquisition_campaign IS NULL
      AND acquisition_content IS NULL
      AND acquisition_first_seen_at IS NULL;

    IF legacy_unknown <> 1 THEN
        RAISE EXCEPTION 'legacy user was rewritten or no longer unknown';
    END IF;

    SELECT count(*)
    INTO column_comments
    FROM pg_description AS d
    JOIN pg_class AS c ON c.oid = d.objoid
    JOIN pg_attribute AS a ON a.attrelid = c.oid AND a.attnum = d.objsubid
    WHERE c.relname = 'users'
      AND a.attname LIKE 'acquisition_%';

    IF column_comments <> 5 THEN
        RAISE EXCEPTION 'expected 5 acquisition column comments, got %', column_comments;
    END IF;

    SELECT count(*)
    INTO new_rows
    FROM users
    WHERE id = 2
      AND acquisition_source IS NULL
       OR id = 3
      AND acquisition_source = 'x'
      AND acquisition_content = 'pinned';

    IF new_rows <> 2 THEN
        RAISE EXCEPTION 'old/new writer compatibility rows were not preserved';
    END IF;
END
$$;
SQL

printf '%s\n' "Acquisition migration assertions passed: idempotent, additive, legacy rows remain unknown."
