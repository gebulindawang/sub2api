package migrations

import (
	"io/fs"
	"strings"
	"testing"
)

func TestMigration517SubsiteNewUserEvents(t *testing.T) {
	const name = "517_subsite_new_user_events.sql"

	raw, err := fs.ReadFile(FS, name)
	if err != nil {
		t.Fatalf("expected migration %s to exist in embedded FS: %v", name, err)
	}
	content := string(raw)

	if !containsActiveLockTimeout(content) {
		t.Fatalf("migration %s must contain an active SET LOCAL lock_timeout statement", name)
	}
	for _, want := range []string{
		"CREATE TABLE IF NOT EXISTS subsite_new_user_events",
		"idx_subsite_new_user_events_subsite_occurred",
		"ON subsite_new_user_events (subsite_id, occurred_at)",
		"GRANT SELECT, INSERT, UPDATE, DELETE ON TABLE %I.subsite_new_user_events TO sub2api_app",
		"GRANT USAGE, SELECT ON SEQUENCE %I.subsite_new_user_events_id_seq TO sub2api_app",
	} {
		if !strings.Contains(content, want) {
			t.Fatalf("migration %s must contain %q", name, want)
		}
	}
	if strings.Contains(strings.ToUpper(content), "CONCURRENTLY") {
		t.Fatalf("migration %s must stay transactional and must not use CONCURRENTLY", name)
	}
	if violations := validateNewMigrations(FS, migrationGuardBaseline, publishedMigrationPrefixHistory); len(violations) > 0 {
		t.Fatalf("migration guard violations:\n- %s", strings.Join(violations, "\n- "))
	}
}
