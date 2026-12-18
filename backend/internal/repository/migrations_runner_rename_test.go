package repository

import (
	"database/sql"
	"errors"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestCheckMigrationsRecognizesRenamedHistory(t *testing.T) {
	for _, pair := range [][2]string{
		{"324_user_debt.sql", "323_user_debt.sql"},
		{"325_crypto_signer_audit_actor.sql", "323_crypto_signer_audit_actor.sql"},
		{"495_explicit_observer_role.sql", "489_explicit_observer_role.sql"},
		{"495_explicit_observer_role.sql", "448_explicit_observer_role.sql"},
		{"495_explicit_observer_role.sql", "468_explicit_observer_role.sql"},
		{"496_user_acquisition_attribution.sql", "490_user_acquisition_attribution.sql"},
		{"496_user_acquisition_attribution.sql", "469_user_acquisition_attribution.sql"},
	} {
		current, previous := pair[0], pair[1]
		t.Run(current, func(t *testing.T) {
			content, err := migrations.FS.ReadFile(current)
			require.NoError(t, err)
			checksum := migrationTestChecksum(strings.TrimSpace(string(content)))
			for _, tc := range []struct {
				name, old, currentChecksum, wantErr string
				modified                            bool
				empty                               bool
				withExtraSpace                      bool
			}{
				{name: "previous filename only", old: checksum},
				{name: "both valid", old: checksum, currentChecksum: checksum},
				{name: "current filename only", currentChecksum: checksum},
				{name: "no history", wantErr: "pending migration"},
				{name: "previous checksum mismatch", old: "wrong", wantErr: "checksum mismatch for previous name"},
				{name: "current mismatch cannot fall back", currentChecksum: "wrong", old: checksum, wantErr: "checksum mismatch"},
				{name: "matching hash of different SQL", old: migrationTestChecksum("SELECT 1;"), modified: true, wantErr: "checksum mismatch for renamed file"},
				{name: "empty renamed file is not skipped", old: checksum, empty: true, wantErr: "checksum mismatch for renamed file"},
				{name: "extra whitespace changes exact SQL file hash", old: checksum, withExtraSpace: true, wantErr: "checksum mismatch for renamed file"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					db, mock, err := sqlmock.New()
					require.NoError(t, err)
					defer func() { _ = db.Close() }()
					rows := sqlmock.NewRows([]string{"filename", "checksum"}).AddRow("323_unrelated.sql", checksum)
					if tc.old != "" {
						rows.AddRow(previous, tc.old)
					}
					if tc.currentChecksum != "" {
						rows.AddRow(current, tc.currentChecksum)
					}
					mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(rows)
					data := content
					if tc.modified {
						data = []byte("SELECT 1;")
					}
					if tc.empty {
						data = []byte(" \n")
					}
					if tc.withExtraSpace {
						data = []byte(string(content) + "\n")
					}
					err = checkMigrationsFS(t.Context(), db, fstest.MapFS{current: {Data: data}})
					if tc.wantErr != "" {
						require.ErrorContains(t, err, tc.wantErr)
					} else {
						require.NoError(t, err)
					}
					require.NoError(t, mock.ExpectationsWereMet())
				})
			}
		})
	}
}

func TestApplyMigrationsRejectsEmptyRenamedSQL(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	prepareMigrationsBootstrapExpectations(mock)
	mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))
	err = applyMigrationsFS(t.Context(), db, fstest.MapFS{"324_user_debt.sql": {Data: []byte(" \n")}})
	require.ErrorContains(t, err, "checksum mismatch for renamed file")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyMigrationsRenamedHistory(t *testing.T) {
	const current = "324_user_debt.sql"
	const previous = "323_user_debt.sql"
	const lookup = "SELECT checksum FROM schema_migrations WHERE filename = $1"
	content, err := migrations.FS.ReadFile(current)
	require.NoError(t, err)
	checksum := migrationTestChecksum(strings.TrimSpace(string(content)))
	lookupErr := errors.New("history read failed")
	for _, tc := range []struct {
		name, oldChecksum, wantErr string
		oldErr                     error
		fresh                      bool
	}{
		{name: "keep previous entry and skip SQL", oldChecksum: checksum},
		{name: "modified previous entry stops execution", oldChecksum: "wrong", wantErr: "checksum mismatch for previous name"},
		{name: "history read failure stops execution", oldErr: lookupErr, wantErr: lookupErr.Error()},
		{name: "fresh database applies and records current name", oldErr: sql.ErrNoRows, fresh: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			prepareMigrationsBootstrapExpectations(mock)
			mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs(current).WillReturnError(sql.ErrNoRows)
			old := mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs(previous)
			if tc.oldErr == nil {
				old.WillReturnRows(sqlmock.NewRows([]string{"checksum"}).AddRow(tc.oldChecksum))
			} else {
				old.WillReturnError(tc.oldErr)
			}
			if tc.fresh {
				mock.ExpectBegin()
				mock.ExpectExec(regexp.QuoteMeta(strings.TrimSpace(string(content)))).WillReturnResult(sqlmock.NewResult(0, 0))
				mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)")).
					WithArgs(current, checksum).WillReturnResult(sqlmock.NewResult(0, 1))
				mock.ExpectCommit()
			}
			mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))
			err = applyMigrationsFS(t.Context(), db, fstest.MapFS{current: {Data: content}})
			if tc.wantErr != "" {
				require.ErrorContains(t, err, tc.wantErr)
			} else {
				require.NoError(t, err)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestApplyMigrationsLegacyObserverStillAppliesUpstream(t *testing.T) {
	for _, tc := range []struct{ old, upstream string }{
		{"489_explicit_observer_role.sql", "489_support_tickets_user_day_index_notx.sql"},
		{"448_explicit_observer_role.sql", "448_usage_dashboard_hourly_dirty_buckets.sql"},
		{"468_explicit_observer_role.sql", "468_drop_dead_and_redundant_usage_logs_indexes_notx.sql"},
	} {
		t.Run(tc.old, func(t *testing.T) {
			checkLegacyObserverMigration(t, tc.old, tc.upstream)
		})
	}
}

func checkLegacyObserverMigration(t *testing.T, legacyObserver, upstream string) {
	const observer = "495_explicit_observer_role.sql"
	const observerChecksum = "bc6dde4e542b46ef91e19e69f5ba1ef2fcf9ccd12365b272daa643ddf418b039"

	observerContent, err := migrations.FS.ReadFile(observer)
	require.NoError(t, err)
	data, err := migrations.FS.ReadFile(upstream)
	require.NoError(t, err)
	upstreamContent := strings.TrimSpace(string(data))

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	prepareMigrationsBootstrapExpectations(mock)

	mock.ExpectQuery(regexp.QuoteMeta("SELECT checksum FROM schema_migrations WHERE filename = $1")).WithArgs(upstream).WillReturnError(sql.ErrNoRows)
	if strings.HasSuffix(upstream, "_notx.sql") {
		expectNonTransactionalTimeoutsDisabled(mock)
		if upstream == supportTicketsUserDayIndexMigration {
			mock.ExpectQuery("SELECT EXISTS \\(").WithArgs(supportTicketsUserDayIndex).
				WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(false))
			mock.ExpectExec(regexp.QuoteMeta(strings.TrimSpace(splitSQLStatements(upstreamContent)[0]))).WillReturnResult(sqlmock.NewResult(0, 0))
		} else {
			mock.ExpectExec("DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_upstream_model_mismatch_created_at").WillReturnResult(sqlmock.NewResult(0, 0))
			mock.ExpectExec("DROP INDEX CONCURRENTLY IF EXISTS idx_usage_logs_account_id").WillReturnResult(sqlmock.NewResult(0, 0))
		}
		expectNonTransactionalTimeoutsReset(mock)
	} else {
		mock.ExpectBegin()
		mock.ExpectExec(regexp.QuoteMeta(upstreamContent)).WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)")).
		WithArgs(upstream, migrationTestChecksum(upstreamContent)).WillReturnResult(sqlmock.NewResult(0, 1))
	if !strings.HasSuffix(upstream, "_notx.sql") {
		mock.ExpectCommit()
	}

	mock.ExpectQuery(regexp.QuoteMeta("SELECT checksum FROM schema_migrations WHERE filename = $1")).WithArgs(observer).WillReturnError(sql.ErrNoRows)
	for _, previous := range []string{
		"489_explicit_observer_role.sql",
		"468_explicit_observer_role.sql",
		"448_explicit_observer_role.sql",
		"431_explicit_observer_role.sql",
		"418_explicit_observer_role.sql",
		"408_explicit_observer_role.sql",
		"445_explicit_observer_role.sql",
	} {
		lookup := mock.ExpectQuery(regexp.QuoteMeta("SELECT checksum FROM schema_migrations WHERE filename = $1")).WithArgs(previous)
		if previous == legacyObserver {
			lookup.WillReturnRows(sqlmock.NewRows([]string{"checksum"}).AddRow(observerChecksum))
		} else {
			lookup.WillReturnError(sql.ErrNoRows)
		}
	}
	mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))

	err = applyMigrationsFS(t.Context(), db, fstest.MapFS{
		upstream: {Data: []byte(upstreamContent)},
		observer: {Data: observerContent},
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestApplyMigrationsLegacyAcquisitionStillAppliesUpstream469(t *testing.T) {
	const current = "496_user_acquisition_attribution.sql"
	const previous = "469_user_acquisition_attribution.sql"
	const upstream = "469_drop_unused_user_traffic_client_request_id_index_notx.sql"
	const lookup = "SELECT checksum FROM schema_migrations WHERE filename = $1"
	acquisitionSQL, err := migrations.FS.ReadFile(current)
	require.NoError(t, err)
	indexSQL, err := migrations.FS.ReadFile(upstream)
	require.NoError(t, err)

	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	prepareMigrationsBootstrapExpectations(mock)
	mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs(upstream).WillReturnError(sql.ErrNoRows)
	expectNonTransactionalTimeoutsDisabled(mock)
	mock.ExpectExec("DROP INDEX CONCURRENTLY IF EXISTS idx_user_traffic_events_client_request_id").WillReturnResult(sqlmock.NewResult(0, 0))
	expectNonTransactionalTimeoutsReset(mock)
	mock.ExpectExec(regexp.QuoteMeta("INSERT INTO schema_migrations (filename, checksum) VALUES ($1, $2)")).
		WithArgs(upstream, migrationTestChecksum(strings.TrimSpace(string(indexSQL)))).WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs(current).WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs("490_user_acquisition_attribution.sql").WillReturnError(sql.ErrNoRows)
	mock.ExpectQuery(regexp.QuoteMeta(lookup)).WithArgs(previous).
		WillReturnRows(sqlmock.NewRows([]string{"checksum"}).AddRow("8a4864e1428a5a0b47bbf5ce3f9981af3f7969e1fa22217d019157854fc18c89"))
	mock.ExpectExec(regexp.QuoteMeta("SELECT pg_advisory_unlock($1)")).WithArgs(migrationsAdvisoryLockID).WillReturnResult(sqlmock.NewResult(0, 1))

	err = applyMigrationsFS(t.Context(), db, fstest.MapFS{
		upstream: {Data: indexSQL},
		current:  {Data: acquisitionSQL},
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}
