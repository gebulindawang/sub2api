//go:build integration

package repository

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func menghuanMigrationDB(t *testing.T) *sql.DB {
	t.Helper()
	schema := "mh_migration_" + uuid.NewString()[:8]
	_, err := integrationDB.ExecContext(t.Context(), "CREATE SCHEMA "+pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	connection, err := url.Parse(integrationDSN)
	require.NoError(t, err)
	query := connection.Query()
	query.Set("search_path", schema)
	connection.RawQuery = query.Encode()
	database, err := sql.Open("postgres", connection.String())
	require.NoError(t, err)
	database.SetMaxOpenConns(4)
	t.Cleanup(func() {
		require.NoError(t, database.Close())
		_, err := integrationDB.ExecContext(context.Background(), "DROP SCHEMA "+pq.QuoteIdentifier(schema)+" CASCADE")
		require.NoError(t, err)
	})
	_, err = database.ExecContext(t.Context(), `CREATE TABLE users (id BIGINT PRIMARY KEY, role TEXT NOT NULL);
		INSERT INTO users VALUES (1,'admin'),(2,'admin'),(3,'user');
		CREATE TABLE support_tickets (user_id BIGINT, creation_day DATE, CONSTRAINT support_tickets_user_day_unique UNIQUE(user_id, creation_day));`)
	require.NoError(t, err)
	_, err = database.ExecContext(t.Context(), atlasSchemaRevisionsTableDDL)
	require.NoError(t, err)
	return database
}

func menghuanMigrationFiles(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	for _, name := range []string{supportTicketsUserDayIndexMigration, "490_support_tickets_drop_user_day_unique.sql", "495_explicit_observer_role.sql", "496_user_acquisition_attribution.sql"} {
		contents, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		files[name] = &fstest.MapFile{Data: contents}
	}
	return files
}

func TestMenghuanMigrationPostgresPublished384PrefixHistory(t *testing.T) {
	database := menghuanMigrationDB(t)
	require.NoError(t, applyMigrationsFS(t.Context(), database, fstest.MapFS{}))

	files := fstest.MapFS{}
	for _, name := range []string{
		"384_announcement_english_content.sql",
		"384_subsite_default_rebate_mode_hybrid.sql",
	} {
		raw, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, checksum, err := readMigrationSQL(migrations.FS, name)
		require.NoError(t, err)
		_, err = database.ExecContext(t.Context(), `
			INSERT INTO schema_migrations(filename, checksum, applied_at)
			VALUES ($1, $2, '2020-01-01'::timestamptz)
		`, name, checksum)
		require.NoError(t, err)
		files[name] = &fstest.MapFile{Data: raw}
	}

	// These two historical files cannot execute against this fixture because it
	// has no announcements or subsites tables. Matching filename and checksum
	// must let an upgraded database skip both without shadowing either file.
	require.NoError(t, applyMigrationsFS(t.Context(), database, files))
	require.NoError(t, checkMigrationsFS(t.Context(), database, files))
	var count int
	require.NoError(t, database.QueryRowContext(t.Context(), `
		SELECT count(*) FROM schema_migrations
		WHERE filename IN ('384_announcement_english_content.sql', '384_subsite_default_rebate_mode_hybrid.sql')
	`).Scan(&count))
	require.Equal(t, 2, count)
}

func TestMenghuanMigrationPostgresHistoryAliases(t *testing.T) {
	observer := renamedMigrations["495_explicit_observer_role.sql"].histories()
	attribution := renamedMigrations["496_user_acquisition_attribution.sql"].histories()
	for _, history := range append(observer, attribution...) {
		t.Run(history.previousName, func(t *testing.T) {
			database := menghuanMigrationDB(t)
			require.NoError(t, applyMigrationsFS(t.Context(), database, fstest.MapFS{}))
			_, err := database.ExecContext(t.Context(), `ALTER TABLE users ADD COLUMN role_version BIGINT NOT NULL DEFAULT 0,
				ADD COLUMN acquisition_source VARCHAR(16); UPDATE users SET acquisition_source='x' WHERE id=2;`)
			require.NoError(t, err)
			_, err = database.ExecContext(t.Context(), `INSERT INTO schema_migrations(filename,checksum,applied_at) VALUES ($1,$2,'2020-01-01'::timestamptz)`, history.previousName, history.checksum)
			require.NoError(t, err)
			files := menghuanMigrationFiles(t)
			if history.previousName == attribution[0].previousName || history.previousName == attribution[1].previousName {
				_, err = database.ExecContext(t.Context(), `INSERT INTO schema_migrations(filename,checksum) VALUES ($1,$2)`, observer[0].previousName, observer[0].checksum)
				require.NoError(t, err)
			}
			require.NoError(t, applyMigrationsFS(t.Context(), database, files))
			require.NoError(t, applyMigrationsFS(t.Context(), database, files))
			require.NoError(t, checkMigrationsFS(t.Context(), database, files))
			var role, source, recorded string
			require.NoError(t, database.QueryRow(`SELECT role,acquisition_source FROM users WHERE id=2`).Scan(&role, &source))
			require.Equal(t, "admin", role)
			require.Equal(t, "x", source)
			require.NoError(t, database.QueryRow(`SELECT checksum || ':' || extract(year FROM applied_at)::text FROM schema_migrations WHERE filename=$1`, history.previousName).Scan(&recorded))
			require.Equal(t, history.checksum+":2020", recorded)
			var upstream int
			require.NoError(t, database.QueryRow(`SELECT count(*) FROM schema_migrations WHERE filename IN ($1,$2)`, supportTicketsUserDayIndexMigration, "490_support_tickets_drop_user_day_unique.sql").Scan(&upstream))
			require.Equal(t, 2, upstream)
			var valid bool
			require.NoError(t, database.QueryRow(`SELECT indisvalid FROM pg_index WHERE indexrelid='idx_support_tickets_user_creation_day'::regclass`).Scan(&valid))
			require.True(t, valid)
			_, err = database.Exec(`INSERT INTO support_tickets VALUES(2,current_date),(2,current_date)`)
			require.NoError(t, err)
		})
	}
}

func TestMenghuanMigrationPostgresBadHistoryRejected(t *testing.T) {
	for name, rename := range renamedMigrations {
		if name != "495_explicit_observer_role.sql" && name != "496_user_acquisition_attribution.sql" {
			continue
		}
		for _, history := range rename.histories() {
			t.Run(history.previousName, func(t *testing.T) {
				database := menghuanMigrationDB(t)
				require.NoError(t, applyMigrationsFS(t.Context(), database, fstest.MapFS{}))
				_, err := database.Exec(`INSERT INTO schema_migrations(filename,checksum) VALUES($1,'bad-checksum')`, history.previousName)
				require.NoError(t, err)
				files := fstest.MapFS{name: menghuanMigrationFiles(t)[name]}
				require.ErrorContains(t, applyMigrationsFS(t.Context(), database, files), "checksum mismatch for previous name")
				require.ErrorContains(t, checkMigrationsFS(t.Context(), database, files), "checksum mismatch for previous name")
				var role string
				require.NoError(t, database.QueryRow(`SELECT role FROM users WHERE id=2`).Scan(&role))
				require.Equal(t, "admin", role)
			})
		}
	}
}

func TestMenghuanMigrationPostgresFailureResumesAtomically(t *testing.T) {
	database := menghuanMigrationDB(t)
	files := fstest.MapFS{
		"001_prepare.sql": {Data: []byte(`CREATE TABLE journal_test(value INTEGER);`)},
		"002_retry.sql":   {Data: []byte(`INSERT INTO journal_test VALUES(1); INSERT INTO missing_target VALUES(1);`)},
	}
	require.ErrorContains(t, applyMigrationsFS(t.Context(), database, files), "missing_target")
	var count int
	require.NoError(t, database.QueryRow(`SELECT count(*) FROM journal_test`).Scan(&count))
	require.Zero(t, count)
	require.NoError(t, database.QueryRow(`SELECT count(*) FROM schema_migrations`).Scan(&count))
	require.Equal(t, 1, count)
	_, err := database.Exec(`CREATE TABLE missing_target(value INTEGER)`)
	require.NoError(t, err)
	require.NoError(t, applyMigrationsFS(t.Context(), database, files))
	require.NoError(t, applyMigrationsFS(t.Context(), database, files))
	require.NoError(t, database.QueryRow(`SELECT count(*) FROM journal_test`).Scan(&count))
	require.Equal(t, 1, count)
}

func TestMenghuanMigrationPostgresSessionLockWait(t *testing.T) {
	database := menghuanMigrationDB(t)
	connection, err := integrationDB.Conn(t.Context())
	require.NoError(t, err)
	defer func() { require.NoError(t, connection.Close()) }()
	_, err = connection.ExecContext(t.Context(), "SELECT pg_advisory_lock($1)", migrationsAdvisoryLockID)
	require.NoError(t, err)
	locked := true
	defer func() {
		if locked {
			require.NoError(t, pgAdvisoryUnlock(context.Background(), connection))
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 650*time.Millisecond)
	defer cancel()
	start := time.Now()
	require.ErrorContains(t, applyMigrationsFS(ctx, database, fstest.MapFS{}), "acquire migrations lock")
	require.GreaterOrEqual(t, time.Since(start), 600*time.Millisecond)
	require.NoError(t, pgAdvisoryUnlock(t.Context(), connection))
	locked = false
	require.NoError(t, applyMigrationsFS(t.Context(), database, fstest.MapFS{}))
}

func TestMenghuanMigrationPostgresRoleDDLWaitAndRetry(t *testing.T) {
	database := menghuanMigrationDB(t)
	transaction, err := database.BeginTx(t.Context(), nil)
	require.NoError(t, err)
	defer func() { _ = transaction.Rollback() }()
	_, err = transaction.Exec(`LOCK TABLE users IN ACCESS SHARE MODE`)
	require.NoError(t, err)
	files := fstest.MapFS{"495_explicit_observer_role.sql": menghuanMigrationFiles(t)["495_explicit_observer_role.sql"]}
	start := time.Now()
	require.ErrorContains(t, applyMigrationsFS(t.Context(), database, files), "lock timeout")
	require.GreaterOrEqual(t, time.Since(start), 4*time.Second)
	require.NoError(t, transaction.Rollback())
	require.NoError(t, applyMigrationsFS(t.Context(), database, files))
	var role string
	require.NoError(t, database.QueryRow(`SELECT role FROM users WHERE id=2`).Scan(&role))
	require.Equal(t, "observer", role)
	_, err = database.Exec(`UPDATE users SET role='admin' WHERE id=2`)
	require.NoError(t, err)
	require.NoError(t, applyMigrationsFS(t.Context(), database, files))
	require.NoError(t, database.QueryRow(`SELECT role FROM users WHERE id=2`).Scan(&role))
	require.Equal(t, "admin", role)
	t.Logf("DDL lock timeout and successful retry verified in %s", time.Since(start))
}

func TestMenghuanMigrationPostgresUnprivilegedRoleRejected(t *testing.T) {
	database := menghuanMigrationDB(t)
	database.SetMaxOpenConns(1)
	role := "mh_migration_role_" + uuid.NewString()[:8]
	_, err := integrationDB.Exec(`CREATE ROLE ` + pq.QuoteIdentifier(role) + ` NOLOGIN`)
	require.NoError(t, err)
	var schema string
	require.NoError(t, database.QueryRow(`SELECT current_schema()`).Scan(&schema))
	_, err = database.Exec(`GRANT USAGE ON SCHEMA ` + pq.QuoteIdentifier(schema) + ` TO ` + pq.QuoteIdentifier(role))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := integrationDB.Exec(`REVOKE USAGE ON SCHEMA ` + pq.QuoteIdentifier(schema) + ` FROM ` + pq.QuoteIdentifier(role))
		require.NoError(t, err)
		_, err = integrationDB.Exec(`DROP ROLE ` + pq.QuoteIdentifier(role))
		require.NoError(t, err)
	})
	_, err = database.Exec(`SET ROLE ` + pq.QuoteIdentifier(role))
	require.NoError(t, err)
	err = applyMigrationsFS(t.Context(), database, fstest.MapFS{})
	require.Error(t, err)
	require.Contains(t, fmt.Sprint(err), "permission denied")
	_, err = database.Exec(`RESET ROLE`)
	require.NoError(t, err)
	require.NoError(t, applyMigrationsFS(t.Context(), database, menghuanMigrationFiles(t)))
}
