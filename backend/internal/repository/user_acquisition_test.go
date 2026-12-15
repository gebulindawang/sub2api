package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/acquisition"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func acquisitionTouchContext(ctx context.Context, content string, seenAt time.Time) context.Context {
	return acquisition.WithTouch(ctx, acquisition.Touch{
		Source:      acquisition.SourceX,
		Medium:      acquisition.MediumSocial,
		Campaign:    acquisition.Campaign,
		Content:     content,
		FirstSeenAt: seenAt,
	})
}

func requireStoredAcquisition(t *testing.T, repo *userRepository, userID int64, signupSource, content string, seenAt time.Time) {
	t.Helper()
	rows, err := repo.sql.QueryContext(context.Background(), `
		SELECT signup_source, acquisition_source, acquisition_medium, acquisition_campaign,
		       acquisition_content, acquisition_first_seen_at
		FROM users WHERE id = $1`, userID)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	require.True(t, rows.Next())
	var storedSignupSource string
	var source, medium, campaign, storedContent *string
	var storedSeenAt *time.Time
	require.NoError(t, rows.Scan(&storedSignupSource, &source, &medium, &campaign, &storedContent, &storedSeenAt))
	require.Equal(t, signupSource, storedSignupSource)
	if content == "" {
		require.Nil(t, source)
		require.Nil(t, medium)
		require.Nil(t, campaign)
		require.Nil(t, storedContent)
		require.Nil(t, storedSeenAt)
		return
	}
	require.Equal(t, service.UserPtr(acquisition.SourceX), source)
	require.Equal(t, service.UserPtr(acquisition.MediumSocial), medium)
	require.Equal(t, service.UserPtr(acquisition.Campaign), campaign)
	require.Equal(t, &content, storedContent)
	require.NotNil(t, storedSeenAt)
	require.True(t, seenAt.Equal(*storedSeenAt))
}

func TestUserRepositoryWritesAcquisitionOnlyOnNewUserInsert(t *testing.T) {
	repo, _ := newUserEntRepo(t)
	ctx := context.Background()
	seenAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	emailUser := &service.User{
		Email:        "profile@example.com",
		Username:     "profile-user",
		PasswordHash: "hash",
		Role:         service.RoleUser,
		Status:       service.StatusActive,
		SignupSource: "email",
	}
	require.NoError(t, repo.CreateWithRegistrationGuards(
		acquisitionTouchContext(ctx, acquisition.ContentProfile, seenAt), emailUser,
		service.RegistrationGuardOptions{GuardEmailAlias: true, DomainLimit: "example.com"},
	))
	requireStoredAcquisition(t, repo, emailUser.ID, "email", acquisition.ContentProfile, seenAt)

	oauthUser := &service.User{
		Email:        "oauth@example.com",
		Username:     "oauth-user",
		PasswordHash: "hash",
		Role:         service.RoleUser,
		Status:       service.StatusActive,
		SignupSource: "linuxdo",
	}
	require.NoError(t, repo.CreateWithEmailAliasGuard(
		acquisitionTouchContext(ctx, acquisition.ContentPinned, seenAt.Add(time.Minute)),
		oauthUser,
	))

	requireStoredAcquisition(t, repo, oauthUser.ID, "linuxdo", acquisition.ContentPinned, seenAt.Add(time.Minute))

	// Closing a successfully registered account preserves its historical acquisition.
	require.NoError(t, repo.Delete(ctx, oauthUser.ID))
	requireStoredAcquisition(t, repo, oauthUser.ID, "linuxdo", acquisition.ContentPinned, seenAt.Add(time.Minute))
}

func TestUserRepositoryDoesNotBackfillExistingUsersOrMoveFirstTouch(t *testing.T) {
	repo, _ := newUserEntRepo(t)
	ctx := context.Background()
	seenAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	legacy := &service.User{
		Email:        "legacy@example.com",
		Username:     "legacy",
		PasswordHash: "hash",
		Role:         service.RoleUser,
		Status:       service.StatusActive,
	}
	require.NoError(t, repo.Create(ctx, legacy))

	duplicate := &service.User{
		Email:        legacy.Email,
		Username:     "duplicate",
		PasswordHash: "hash",
		Role:         service.RoleUser,
		Status:       service.StatusActive,
	}
	require.ErrorIs(t, repo.Create(
		acquisitionTouchContext(ctx, acquisition.ContentUnmarked, seenAt),
		duplicate,
	), service.ErrEmailExists)

	requireStoredAcquisition(t, repo, legacy.ID, "email", "", time.Time{})

	legacy.Username = "legacy-updated"
	require.NoError(t, repo.Update(
		acquisitionTouchContext(ctx, acquisition.ContentProfile, seenAt.Add(time.Hour)),
		legacy,
		service.UserUpdateFields{Username: true},
	))
	requireStoredAcquisition(t, repo, legacy.ID, "email", "", time.Time{})

	attributed := &service.User{
		Email:        "attributed@example.com",
		Username:     "attributed",
		PasswordHash: "hash",
		Role:         service.RoleUser,
		Status:       service.StatusActive,
	}
	require.NoError(t, repo.Create(
		acquisitionTouchContext(ctx, acquisition.ContentProfile, seenAt),
		attributed,
	))
	attributed.Username = "attributed-updated"
	require.NoError(t, repo.Update(
		acquisitionTouchContext(ctx, acquisition.ContentPinned, seenAt.Add(24*time.Hour)),
		attributed,
		service.UserUpdateFields{Username: true},
	))

	requireStoredAcquisition(t, repo, attributed.ID, "email", acquisition.ContentProfile, seenAt)
}
