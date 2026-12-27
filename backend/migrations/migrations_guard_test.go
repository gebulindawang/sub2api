package migrations

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
)

const migrationGuardBaseline = 407

var (
	migrationPrefixRe = regexp.MustCompile(`^(\d+)`)
	lockTimeoutStmtRe = regexp.MustCompile(`(?i)\bSET\s+LOCAL\s+lock_timeout\b`)
)

// validateNewMigrations enforces two invariants for any SQL migration numbered > migrationGuardBaseline:
//  1. Its numeric prefix must be unique, except an explicitly supplied complete historical
//     group whose exact filenames and source-byte SHA256 values all match.
//  2. Non-*_notx.sql migrations must set a transaction-scoped lock_timeout (SET LOCAL lock_timeout)
//     to avoid blocking live production queries during blue-green upgrades.
func validateNewMigrations(fsys fs.FS, baseline int, history ...map[int]map[string]string) []string {
	files, err := fs.Glob(fsys, "*.sql")
	if err != nil {
		return []string{fmt.Sprintf("glob *.sql: %v", err)}
	}
	sort.Strings(files)

	var violations []string
	prefixGroups := make(map[int][]string)

	for _, name := range files {
		matches := migrationPrefixRe.FindStringSubmatch(name)
		if len(matches) < 2 {
			continue
		}
		num, err := strconv.Atoi(matches[1])
		if err != nil || num <= baseline {
			continue
		}

		prefixGroups[num] = append(prefixGroups[num], name)

		if strings.HasSuffix(strings.ToLower(name), "_notx.sql") {
			continue
		}

		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			violations = append(violations, fmt.Sprintf("read %s: %v", name, err))
			continue
		}
		if !containsActiveLockTimeout(string(raw)) {
			violations = append(violations, fmt.Sprintf(
				"transactional migration %s (> %d) must contain SET LOCAL lock_timeout",
				name, baseline,
			))
		}
	}

	var historical map[int]map[string]string
	if len(history) > 0 {
		historical = history[0]
	}
	prefixes := make([]int, 0, len(prefixGroups)+len(historical))
	for prefix := range prefixGroups {
		prefixes = append(prefixes, prefix)
	}
	for prefix := range historical {
		if _, present := prefixGroups[prefix]; !present {
			prefixes = append(prefixes, prefix)
		}
	}
	sort.Ints(prefixes)
	for _, prefix := range prefixes {
		names := prefixGroups[prefix]
		expected, historicalGroup := historical[prefix]
		if !historicalGroup {
			if len(names) > 1 {
				violations = append(violations, fmt.Sprintf("duplicate numeric migration prefix %d (> %d): %s", prefix, baseline, strings.Join(names, ", ")))
			}
			continue
		}
		if len(names) != len(expected) {
			violations = append(violations, fmt.Sprintf("historical migration prefix %d requires exactly %d files, got %d", prefix, len(expected), len(names)))
		}
		for _, name := range names {
			checksum, known := expected[name]
			if !known {
				violations = append(violations, fmt.Sprintf("unrecognized file in historical migration prefix %d: %s", prefix, name))
				continue
			}
			raw, err := fs.ReadFile(fsys, name)
			if err != nil || fmt.Sprintf("%x", sha256.Sum256(raw)) != checksum {
				violations = append(violations, fmt.Sprintf("historical migration checksum mismatch: %s", name))
			}
		}
	}

	return violations
}

func isSQLIdentStart(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
}

func isSQLIdentCont(c byte) bool {
	return isSQLIdentStart(c) || (c >= '0' && c <= '9')
}

// dollarQuoteTag parses a PostgreSQL dollar-quote delimiter ($$ or $tag$) at s[pos].
func dollarQuoteTag(s string, pos int) (string, bool) {
	if pos >= len(s) || s[pos] != '$' {
		return "", false
	}
	if pos+1 < len(s) && s[pos+1] == '$' {
		return "$$", true
	}
	if pos+1 >= len(s) || !isSQLIdentStart(s[pos+1]) {
		return "", false
	}
	for j := pos + 2; j < len(s); j++ {
		if s[j] == '$' {
			return s[pos : j+1], true
		}
		if !isSQLIdentCont(s[j]) {
			return "", false
		}
	}
	return "", false
}

// containsActiveLockTimeout strips PostgreSQL comments (-- line comments and nested /* ... */
// block comments), quoted identifiers ("..."), and string literals ('...' and $tag$...$tag$)
// before checking for SET LOCAL lock_timeout so commented-out lines or string contents cannot
// fool the guard (and comment-like sequences inside string literals cannot swallow real SQL).
func containsActiveLockTimeout(sqlContent string) bool {
	var b strings.Builder
	b.Grow(len(sqlContent))

	inLineComment := false
	blockCommentDepth := 0
	inSingleQuote := false
	singleQuoteEscape := false
	inDoubleQuote := false
	dollarTag := ""

	for i := 0; i < len(sqlContent); i++ {
		if inLineComment {
			if sqlContent[i] == '\n' {
				inLineComment = false
				_ = b.WriteByte('\n')
			}
			continue
		}
		if blockCommentDepth > 0 {
			if sqlContent[i] == '/' && i+1 < len(sqlContent) && sqlContent[i+1] == '*' {
				blockCommentDepth++
				i++
				continue
			}
			if sqlContent[i] == '*' && i+1 < len(sqlContent) && sqlContent[i+1] == '/' {
				blockCommentDepth--
				i++
				if blockCommentDepth == 0 {
					_ = b.WriteByte(' ')
				}
			}
			continue
		}
		if inSingleQuote {
			if singleQuoteEscape && sqlContent[i] == '\\' && i+1 < len(sqlContent) {
				i++
				continue
			}
			if sqlContent[i] == '\'' {
				if i+1 < len(sqlContent) && sqlContent[i+1] == '\'' {
					i++
					continue
				}
				inSingleQuote = false
				singleQuoteEscape = false
				_ = b.WriteByte(' ')
			}
			continue
		}
		if inDoubleQuote {
			if sqlContent[i] == '"' {
				if i+1 < len(sqlContent) && sqlContent[i+1] == '"' {
					i++
					continue
				}
				inDoubleQuote = false
				_ = b.WriteByte(' ')
			}
			continue
		}
		if dollarTag != "" {
			if strings.HasPrefix(sqlContent[i:], dollarTag) {
				i += len(dollarTag) - 1
				dollarTag = ""
				_ = b.WriteByte(' ')
			}
			continue
		}

		if sqlContent[i] == '-' && i+1 < len(sqlContent) && sqlContent[i+1] == '-' {
			inLineComment = true
			i++
			continue
		}
		if sqlContent[i] == '/' && i+1 < len(sqlContent) && sqlContent[i+1] == '*' {
			blockCommentDepth = 1
			i++
			continue
		}
		if sqlContent[i] == '\'' {
			inSingleQuote = true
			singleQuoteEscape = i > 0 &&
				(sqlContent[i-1] == 'e' || sqlContent[i-1] == 'E') &&
				(i == 1 || !isSQLIdentCont(sqlContent[i-2]))
			continue
		}
		if sqlContent[i] == '"' {
			inDoubleQuote = true
			continue
		}
		if sqlContent[i] == '$' {
			if tag, ok := dollarQuoteTag(sqlContent, i); ok {
				dollarTag = tag
				i += len(tag) - 1
				continue
			}
		}
		_ = b.WriteByte(sqlContent[i])
	}

	return lockTimeoutStmtRe.MatchString(b.String())
}

func TestEmbeddedMigrationsMatchVisibleSQLFiles(t *testing.T) {
	want, err := fs.Glob(os.DirFS("."), "[^.]*.sql")
	if err != nil {
		t.Fatal(err)
	}
	got, err := fs.Glob(FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("embedded migrations differ from SQL source files: got %v, want %v", got, want)
	}
}

// These independently published migrations share numeric prefixes. The runner records
// complete filenames and checksums. Preserve their original names and SQL bytes.
var publishedMigrationPrefixHistory = map[int]map[string]string{
	495: {
		"495_explicit_observer_role.sql":                          "1f2f183f06736536ba4433d6bbb2978f95d9bdccdf48920dfb8b70e13334c1c7",
		"495_usage_dashboard_hourly_users_user_id_index_notx.sql": "15a575f75499c032b943d7b458361666b18c6739d262aa654a6fce90b29826d0",
	},
	496: {
		"496_user_acquisition_attribution.sql":       "5eab9548f3b5977f51fee09dce36768926610c5ece65579ea602fceaf9c03ab6",
		"496_user_affiliates_withdrawal_columns.sql": "86b93dfda5dd5c715d386ed5d6993a4b321c2cc497e09f03bcf15ed9b862b341",
	},
	517: {
		"517_deposit_addresses_legacy_status.sql": "d56f1cacec1d72eaa9f69f45124d36902a6fd21e518c0333f99b81034c7e12b5",
		"517_subsite_new_user_events.sql":         "b7763cf08ff36c65de1d4b16f055688bee8782b31be7a309e0e3dc6e1b582626",
	},
}

func TestNewMigrationsGuard(t *testing.T) {
	violations := validateNewMigrations(FS, migrationGuardBaseline, publishedMigrationPrefixHistory)
	if len(violations) > 0 {
		t.Fatalf("migration guard violations:\n- %s", strings.Join(violations, "\n- "))
	}
}

func TestValidateNewMigrationsRules(t *testing.T) {
	t.Run("accepts valid transactional and notx migrations above baseline", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"001_legacy.sql":           &fstest.MapFile{Data: []byte("CREATE TABLE legacy(id INT);")},
			"407_baseline_dup_a.sql":   &fstest.MapFile{Data: []byte("SELECT 1;")},
			"407_baseline_dup_b.sql":   &fstest.MapFile{Data: []byte("SELECT 1;")},
			"408_add_feature.sql":      &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s';\nCREATE TABLE IF NOT EXISTS t(id INT);")},
			"409_add_feature_notx.sql": &fstest.MapFile{Data: []byte("CREATE INDEX CONCURRENTLY IF NOT EXISTS idx_t ON t(id);")},
		}
		if got := validateNewMigrations(mockFS, migrationGuardBaseline); len(got) != 0 {
			t.Fatalf("expected no violations, got %v", got)
		}
	})

	t.Run("rejects duplicate numeric prefix above baseline", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"408_first.sql":  &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s';\nSELECT 1;")},
			"408_second.sql": &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s';\nSELECT 2;")},
		}
		got := validateNewMigrations(mockFS, migrationGuardBaseline)
		if len(got) != 1 || !strings.Contains(got[0], "duplicate numeric migration prefix 408") {
			t.Fatalf("expected duplicate prefix violation, got %v", got)
		}
	})

	t.Run("rejects transactional migration missing SET LOCAL lock_timeout", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"408_missing_timeout.sql": &fstest.MapFile{Data: []byte("-- SET LOCAL lock_timeout = '5s';\n/* SET LOCAL lock_timeout = '5s'; */\nALTER TABLE users ADD COLUMN IF NOT EXISTS x INT;")},
		}
		got := validateNewMigrations(mockFS, migrationGuardBaseline)
		if len(got) != 1 || !strings.Contains(got[0], "must contain SET LOCAL lock_timeout") {
			t.Fatalf("expected missing lock_timeout violation, got %v", got)
		}
	})

	t.Run("rejects nested block comment containing SET LOCAL lock_timeout", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"408_nested_comment.sql": &fstest.MapFile{Data: []byte("/* outer /* inner */ SET LOCAL lock_timeout = '5s'; */\nSELECT 1;")},
		}
		got := validateNewMigrations(mockFS, migrationGuardBaseline)
		if len(got) != 1 || !strings.Contains(got[0], "must contain SET LOCAL lock_timeout") {
			t.Fatalf("expected nested block comment violation, got %v", got)
		}
	})

	t.Run("rejects SET LOCAL lock_timeout inside single-quoted or dollar-quoted string literals", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"408_single_quoted.sql": &fstest.MapFile{Data: []byte("SELECT 'SET LOCAL lock_timeout = ''5s''';")},
			"409_dollar_quoted.sql": &fstest.MapFile{Data: []byte("SELECT $$SET LOCAL lock_timeout = '5s';$$;")},
			"410_tagged_dollar.sql": &fstest.MapFile{Data: []byte("CREATE FUNCTION f() RETURNS void AS $fn$ BEGIN SET LOCAL lock_timeout = '5s'; END; $fn$ LANGUAGE plpgsql;")},
		}
		got := validateNewMigrations(mockFS, migrationGuardBaseline)
		if len(got) != 3 {
			t.Fatalf("expected 3 violations for quoted literals, got %v", got)
		}
	})

	t.Run("does not treat comment openers inside string or dollar-quoted literals as real comments", func(t *testing.T) {
		mockFS := fstest.MapFS{
			"408_quoted_slash_star.sql": &fstest.MapFile{Data: []byte("SELECT '/*';\nSET LOCAL lock_timeout = '5s';\nSELECT 1;")},
			"409_dollar_slash_star.sql": &fstest.MapFile{Data: []byte("SELECT $tag$/*$tag$;\nSET LOCAL lock_timeout = '5s';\nSELECT 1;")},
			"410_escape_quote.sql":      &fstest.MapFile{Data: []byte("SELECT E'foo\\'/*';\nSET LOCAL lock_timeout = '5s';\nSELECT 1;")},
		}
		if got := validateNewMigrations(mockFS, migrationGuardBaseline); len(got) != 0 {
			t.Fatalf("expected no violations when comment openers appear inside literals, got %v", got)
		}
	})
}

func TestPublishedMigrationPrefixHistoryIntegrity(t *testing.T) {
	fixture := func(t *testing.T) fstest.MapFS {
		t.Helper()
		files := fstest.MapFS{}
		for _, names := range publishedMigrationPrefixHistory {
			for name := range names {
				raw, err := fs.ReadFile(FS, name)
				if err != nil {
					t.Fatal(err)
				}
				files[name] = &fstest.MapFile{Data: raw}
			}
		}
		return files
	}
	t.Run("accepts only the complete published groups", func(t *testing.T) {
		if got := validateNewMigrations(fixture(t), migrationGuardBaseline, publishedMigrationPrefixHistory); len(got) != 0 {
			t.Fatal(got)
		}
	})
	for prefix, names := range publishedMigrationPrefixHistory {
		for name := range names {
			for _, mutation := range []string{"remove", "rename", "change content", "remove lock timeout"} {
				t.Run(name+"/"+mutation, func(t *testing.T) {
					files := fixture(t)
					switch mutation {
					case "remove":
						delete(files, name)
					case "rename":
						files[fmt.Sprintf("%d_replacement.sql", prefix)] = files[name]
						delete(files, name)
					case "change content":
						files[name].Data = append(files[name].Data, []byte("\n-- changed")...)
					case "remove lock timeout":
						files[name].Data = []byte("SELECT 1;")
					}
					if got := validateNewMigrations(files, migrationGuardBaseline, publishedMigrationPrefixHistory); len(got) == 0 {
						t.Fatal("modified historical group was accepted")
					}
				})
			}
		}
		t.Run(fmt.Sprintf("%d rejects a third file", prefix), func(t *testing.T) {
			files := fixture(t)
			files[fmt.Sprintf("%d_third.sql", prefix)] = &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s'; SELECT 1;")}
			if got := validateNewMigrations(files, migrationGuardBaseline, publishedMigrationPrefixHistory); len(got) == 0 {
				t.Fatal("third historical prefix file was accepted")
			}
		})
	}
	t.Run("rejects removal of an entire historical group", func(t *testing.T) {
		files := fixture(t)
		for name := range publishedMigrationPrefixHistory[495] {
			delete(files, name)
		}
		if got := validateNewMigrations(files, migrationGuardBaseline, publishedMigrationPrefixHistory); len(got) == 0 {
			t.Fatal("missing historical group was accepted")
		}
	})
	t.Run("keeps every other duplicate prefix forbidden", func(t *testing.T) {
		files := fixture(t)
		files["508_first.sql"] = &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s'; SELECT 1;")}
		files["508_second.sql"] = &fstest.MapFile{Data: []byte("SET LOCAL lock_timeout = '5s'; SELECT 2;")}
		got := validateNewMigrations(files, migrationGuardBaseline, publishedMigrationPrefixHistory)
		if len(got) != 1 || !strings.Contains(got[0], "duplicate numeric migration prefix 508") {
			t.Fatalf("new duplicate escaped validation: %v", got)
		}
	})
}
