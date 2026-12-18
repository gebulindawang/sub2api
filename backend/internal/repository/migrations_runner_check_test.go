package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"testing"
	"testing/fstest"

	"github.com/Wei-Shaw/sub2api/migrations"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
	"github.com/stretchr/testify/require"
)

func TestCheckMigrationsNilDB(t *testing.T) {
	require.EqualError(t, CheckMigrations(context.Background(), nil), "nil sql db")
}

func TestCheckMigrationsFSCurrentAndAllowsHistoricalRows(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	first := "CREATE TABLE first_table(id bigint);"
	second := "ALTER TABLE first_table ADD COLUMN name text;"
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("000_historical_custom.sql", "historical-checksum").
			AddRow("001_first.sql", migrationTestChecksum(first)).
			AddRow("002_second.sql", migrationTestChecksum(second)))

	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql":  &fstest.MapFile{Data: []byte(first)},
		"002_second.sql": &fstest.MapFile{Data: []byte(second)},
		"003_empty.sql":  &fstest.MapFile{Data: []byte(" \n\t")},
	})
	require.NoError(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSPendingFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	first := "SELECT 1;"
	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("001_first.sql", migrationTestChecksum(first)))

	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql":   &fstest.MapFile{Data: []byte(first)},
		"002_pending.sql": &fstest.MapFile{Data: []byte("SELECT 2;")},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "1 pending migration")
	require.Contains(t, err.Error(), "002_pending.sql")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSChecksumMismatchFailsClosed(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).
			AddRow("001_first.sql", "wrong"))

	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
		"001_first.sql": &fstest.MapFile{Data: []byte("SELECT 1;")},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "checksum mismatch")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsObserverRoleLegacyHistory(t *testing.T) {
	const current = "495_explicit_observer_role.sql"
	const shipped468 = "468_explicit_observer_role.sql"
	const shipped448 = "448_explicit_observer_role.sql"
	const shipped431 = "431_explicit_observer_role.sql"
	const shipped418 = "418_explicit_observer_role.sql"
	const shipped408 = "408_explicit_observer_role.sql"
	const shipped445 = "445_explicit_observer_role.sql"
	const legacyChecksum = "9426e84a96e2477e4932bfc55cf01580c345b62112ac1fd5ac984bf8eb5aeea4"
	const observerChecksum = "bc6dde4e542b46ef91e19e69f5ba1ef2fcf9ccd12365b272daa643ddf418b039"

	content, err := migrations.FS.ReadFile(current)
	require.NoError(t, err)
	files := fstest.MapFS{current: {Data: content}}
	for _, tc := range []struct {
		name     string
		previous string
		checksum string
		wantErr  string
	}{
		{name: "verified_489", previous: "489_explicit_observer_role.sql", checksum: observerChecksum},
		{name: "mismatched_489", previous: "489_explicit_observer_role.sql", checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "verified_468", previous: shipped468, checksum: observerChecksum},
		{name: "verified_448", previous: shipped448, checksum: observerChecksum},
		{name: "verified_431", previous: shipped431, checksum: observerChecksum},
		{name: "verified_418", previous: shipped418, checksum: observerChecksum},
		{name: "verified_408", previous: shipped408, checksum: legacyChecksum},
		{name: "verified_445", previous: shipped445, checksum: observerChecksum},
		{name: "mismatched_468", previous: shipped468, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "mismatched_448", previous: shipped448, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "mismatched_431", previous: shipped431, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "mismatched_408", previous: shipped408, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "mismatched_418", previous: shipped418, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
		{name: "mismatched_445", previous: shipped445, checksum: "invalid", wantErr: "checksum mismatch for previous name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
				WillReturnRows(sqlmock.NewRows([]string{"filename", "checksum"}).AddRow(tc.previous, tc.checksum))
			err = checkMigrationsFS(t.Context(), db, files)
			if tc.wantErr == "" {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, tc.wantErr)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestCheckMigrationsFSHistoryReadFailure(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer func() { _ = db.Close() }()

	mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").
		WillReturnError(errors.New("relation does not exist"))

	err = checkMigrationsFS(context.Background(), db, fstest.MapFS{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "run migrations before starting in validate mode")
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestCheckMigrationsFSNonTransactional317IsReadOnly(t *testing.T) {
	content, err := migrations.FS.ReadFile(usageLogsDashboardCoveringIndexesMigration)
	require.NoError(t, err)
	for _, applied := range []bool{false, true} {
		t.Run(map[bool]string{false: "pending", true: "applied"}[applied], func(t *testing.T) {
			db, mock, err := sqlmock.New()
			require.NoError(t, err)
			defer func() { _ = db.Close() }()
			rows := sqlmock.NewRows([]string{"filename", "checksum"})
			if applied {
				rows.AddRow(usageLogsDashboardCoveringIndexesMigration, migrationChecksum(string(content)))
			}
			// No SET, RESET, invalid-index repair, DDL or migration writes allowed.
			mock.ExpectQuery("SELECT filename, checksum FROM schema_migrations").WillReturnRows(rows)
			err = checkMigrationsFS(context.Background(), db, fstest.MapFS{
				usageLogsDashboardCoveringIndexesMigration: &fstest.MapFile{Data: content},
			})
			if applied {
				require.NoError(t, err)
			} else {
				require.ErrorContains(t, err, "1 pending migration(s): "+usageLogsDashboardCoveringIndexesMigration)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func migrationTestChecksum(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}
