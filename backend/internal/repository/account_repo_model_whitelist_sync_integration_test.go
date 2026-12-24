//go:build integration

package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestApplyModelWhitelistAutoSyncGlobalDefaultsPostgresScopeAndClamp(t *testing.T) {
	database := modelWhitelistAutoSyncPostgresDB(t)
	repository := newAccountRepositoryWithSQL(nil, database, nil)
	ctx := t.Context()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)
	lastRunAt := now.Add(-12 * time.Hour)
	nextRunAt := now.Add(48 * time.Hour)

	state := func() map[string]any {
		return map[string]any{
			"consecutive_failures": 0,
			"last_run_at":          lastRunAt.Format(time.RFC3339),
			"next_run_at":          nextRunAt.Format(time.RFC3339),
		}
	}

	insertAccount := func(id int64, subsiteID any, deletedAt any, extra map[string]any) {
		raw, err := json.Marshal(extra)
		require.NoError(t, err)
		_, err = database.ExecContext(ctx, `
			INSERT INTO accounts (id, status, type, subsite_id, deleted_at, extra)
			VALUES ($1, 'active', 'apikey', $2, $3, $4::jsonb)
		`, id, subsiteID, deletedAt, string(raw))
		require.NoError(t, err)
	}

	insertAccount(1, nil, nil, map[string]any{
		"keep":                            "default account",
		"model_whitelist_auto_sync_state": state(),
	})
	insertAccount(2, nil, nil, map[string]any{
		"keep": "explicit opt-out",
		"model_whitelist_auto_sync": map[string]any{
			"enabled":        false,
			"interval_hours": 6,
		},
		"model_whitelist_auto_sync_state": state(),
	})
	insertAccount(3, nil, nil, map[string]any{
		"keep": "use global interval",
		"model_whitelist_auto_sync": map[string]any{
			"enabled":                     true,
			"interval_hours":              6,
			"use_global_default_interval": true,
		},
		"model_whitelist_auto_sync_state": state(),
	})
	insertAccount(4, int64(77), nil, map[string]any{
		"keep":                            "subsite-owned",
		"model_whitelist_auto_sync_state": state(),
	})
	insertAccount(5, nil, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC), map[string]any{
		"keep":                            "deleted",
		"model_whitelist_auto_sync_state": state(),
	})
	insertAccount(6, nil, nil, map[string]any{"keep": "default removed"})
	insertAccount(7, nil, nil, map[string]any{
		"model_whitelist_auto_sync": map[string]any{"enabled": false},
	})
	insertAccount(8, nil, nil, map[string]any{
		"model_whitelist_auto_sync": map[string]any{"enabled": true},
	})
	insertAccount(9, int64(77), nil, map[string]any{"keep": "subsite without override"})

	updated, err := repository.ApplyModelWhitelistAutoSyncGlobalDefaults(ctx, now, 24, false)
	require.NoError(t, err)
	require.EqualValues(t, 2, updated)

	readExtra := func(id int64) map[string]any {
		t.Helper()
		var raw []byte
		require.NoError(t, database.QueryRowContext(ctx, `SELECT extra FROM accounts WHERE id = $1`, id).Scan(&raw))
		var extra map[string]any
		require.NoError(t, json.Unmarshal(raw, &extra))
		return extra
	}
	readNextRunAt := func(id int64) time.Time {
		t.Helper()
		extra := readExtra(id)
		state, ok := extra["model_whitelist_auto_sync_state"].(map[string]any)
		require.True(t, ok)
		value, ok := state["next_run_at"].(string)
		require.True(t, ok)
		parsed, err := time.Parse(time.RFC3339, value)
		require.NoError(t, err)
		return parsed.UTC()
	}
	require.Equal(t, now.Add(12*time.Hour), readNextRunAt(1))
	require.Equal(t, nextRunAt, readNextRunAt(2))
	require.Equal(t, now.Add(12*time.Hour), readNextRunAt(3))
	require.Equal(t, nextRunAt, readNextRunAt(4))
	require.Equal(t, nextRunAt, readNextRunAt(5))
	require.Equal(t, "default account", readExtra(1)["keep"])
	require.Equal(t, "use global interval", readExtra(3)["keep"])

	updated, err = repository.ApplyModelWhitelistAutoSyncGlobalDefaults(ctx, now, 12, true)
	require.NoError(t, err)
	require.EqualValues(t, 5, updated)
	for _, id := range []int64{2, 3, 7, 8} {
		require.NotContains(t, readExtra(id), "model_whitelist_auto_sync")
	}
	require.Equal(t, "explicit opt-out", readExtra(2)["keep"])
	require.Equal(t, "use global interval", readExtra(3)["keep"])
	require.Equal(t, "subsite-owned", readExtra(4)["keep"])
	require.Equal(t, "deleted", readExtra(5)["keep"])
	require.Equal(t, now, readNextRunAt(1))
	require.Equal(t, now, readNextRunAt(2))
	require.Equal(t, now, readNextRunAt(3))
	require.Equal(t, nextRunAt, readNextRunAt(4))
	require.Equal(t, nextRunAt, readNextRunAt(5))
}

func modelWhitelistAutoSyncPostgresDB(t *testing.T) *sql.DB {
	t.Helper()
	schema := "mh_model_sync_" + uuid.NewString()[:8]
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
	_, err = database.ExecContext(t.Context(), `
		CREATE TABLE accounts (
			id BIGINT PRIMARY KEY,
			status TEXT NOT NULL,
			type TEXT NOT NULL,
			subsite_id BIGINT,
			deleted_at TIMESTAMPTZ,
			extra JSONB NOT NULL DEFAULT '{}'::jsonb,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`)
	require.NoError(t, err)
	return database
}
