package repository

import (
	"testing"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/stretchr/testify/require"
)

func TestUserAcquisitionMigrationIsAdditiveAndLeavesUnknownRowsUntouched(t *testing.T) {
	raw, err := migrations.FS.ReadFile("490_user_acquisition_attribution.sql")
	require.NoError(t, err)
	statement := string(raw)

	require.Contains(t, statement, "ADD COLUMN IF NOT EXISTS acquisition_source VARCHAR(16)")
	require.Contains(t, statement, "ADD COLUMN IF NOT EXISTS acquisition_medium VARCHAR(16)")
	require.Contains(t, statement, "ADD COLUMN IF NOT EXISTS acquisition_campaign VARCHAR(32)")
	require.Contains(t, statement, "ADD COLUMN IF NOT EXISTS acquisition_content VARCHAR(16)")
	require.Contains(t, statement, "ADD COLUMN IF NOT EXISTS acquisition_first_seen_at TIMESTAMPTZ")

	require.NotContains(t, statement, " NOT NULL")
	require.NotContains(t, statement, "DEFAULT")
	require.NotContains(t, statement, "UPDATE users")
	require.NotContains(t, statement, "DELETE FROM")
	require.NotContains(t, statement, "ALTER COLUMN")
}
