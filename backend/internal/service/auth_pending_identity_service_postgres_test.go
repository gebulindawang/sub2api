//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/enttest"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

const legacyNullPostgresDSNEnv = "SUB2API_TEST_POSTGRES_DSN"

func newLegacyNullPostgresClient(t *testing.T) *dbent.Client {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv(legacyNullPostgresDSNEnv))
	if dsn == "" {
		t.Skipf("%s is not set", legacyNullPostgresDSNEnv)
	}
	parsed, err := url.Parse(dsn)
	require.NoError(t, err, "the legacy-null PostgreSQL test expects a URL DSN")
	require.NotEmpty(t, parsed.Host, "the legacy-null PostgreSQL test expects a URL DSN")

	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })
	require.NoError(t, admin.Ping())

	dbName := fmt.Sprintf("sub2api_legacy_null_%d_%d", os.Getpid(), time.Now().UnixNano())
	_, err = admin.Exec("CREATE DATABASE " + pq.QuoteIdentifier(dbName))
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec("DROP DATABASE IF EXISTS " + pq.QuoteIdentifier(dbName) + " WITH (FORCE)")
	})

	testURL := *parsed
	testURL.Path = "/" + dbName
	testDB, err := sql.Open("postgres", testURL.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = testDB.Close() })
	require.NoError(t, testDB.Ping())

	client := enttest.NewClient(t, enttest.WithOptions(dbent.Driver(dbent.OpenDB(dbent.DialectPostgres, testDB))))
	for _, name := range []string{"108_auth_identity_foundation_core.sql", "329_auth_identity_subject_hash.sql"} {
		ddl, err := migrations.FS.ReadFile(name)
		require.NoError(t, err)
		_, err = testDB.Exec(string(ddl))
		require.NoError(t, err)
	}
	_, err = testDB.Exec("ALTER TABLE identity_adoption_decisions ALTER COLUMN pending_auth_session_id DROP NOT NULL")
	require.NoError(t, err)
	return client
}

func TestAuthPendingIdentityService_UpsertAdoptionDecision_ClearsLegacyNullSessionReferencePostgres(t *testing.T) {
	client := newLegacyNullPostgresClient(t)
	svc := NewAuthPendingIdentityService(client)
	ctx := context.Background()

	user, err := CreateUserSQL(ctx, client, &User{
		Email: "legacy-null-session-pg@example.com", PasswordHash: "hash", Role: RoleUser, Status: StatusActive,
	})
	require.NoError(t, err)

	identity, err := CreateAuthIdentity(ctx, client, &AuthIdentity{
		UserID:          user.ID,
		ProviderType:    "wechat",
		ProviderKey:     "wechat-main",
		ProviderSubject: UserPtr("legacy-null-session-pg"),
		Metadata:        map[string]any{},
	})
	require.NoError(t, err)

	_, err = client.ExecContext(
		ctx,
		`INSERT INTO identity_adoption_decisions
			(identity_id, adopt_display_name, adopt_avatar, decided_at, created_at, updated_at, pending_auth_session_id)
		VALUES ($1, $2, $3, $4, $5, $6, NULL)`,
		identity.ID,
		true,
		false,
		time.Now().UTC(),
		time.Now().UTC(),
		time.Now().UTC(),
	)
	require.NoError(t, err)
	legacyDecision, err := GetIdentityAdoptionDecisionByIdentityID(ctx, client, identity.ID)
	require.NoError(t, err)
	require.NotNil(t, legacyDecision.IdentityID)

	session, err := svc.CreatePendingSession(ctx, CreatePendingAuthSessionInput{
		Intent: "bind_current_user",
		Identity: PendingAuthIdentityKey{
			ProviderType:    "wechat",
			ProviderKey:     "wechat-main",
			ProviderSubject: "legacy-null-session-pg",
		},
	})
	require.NoError(t, err)

	decision, err := svc.UpsertAdoptionDecision(ctx, PendingIdentityAdoptionDecisionInput{
		PendingAuthSessionID: session.ID,
		IdentityID:           &identity.ID,
		AdoptDisplayName:     false,
		AdoptAvatar:          true,
	})
	require.NoError(t, err)
	require.NotNil(t, decision.IdentityID)
	require.Equal(t, identity.ID, *decision.IdentityID)

	reloadedLegacy, err := GetIdentityAdoptionDecisionByID(ctx, client, legacyDecision.ID)
	require.NoError(t, err)
	require.Nil(t, reloadedLegacy.IdentityID)
}
