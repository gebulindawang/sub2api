//go:build integration

package repository

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler/admin"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Exercise the production JWT middleware, both account writes and the two SQL
// read paths used by cache stats. All rows live in the same rolled-back transaction.
func TestAccountOwnerCreateDuplicateAndCacheStats(t *testing.T) {
	ctx := t.Context()
	tx := testEntTx(t)
	client := tx.Client()
	accounts := newAccountRepositoryWithSQL(client, tx, nil)
	groups := newGroupRepositoryWithSQL(client, tx)
	logs := newUsageLogRepositoryWithSQL(client, tx)
	users := service.NewUserService(newUserRepositoryWithSQL(client, tx), nil, nil, nil)
	pool := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	operator := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	require.NotEqual(t, int64(service.PrimaryAdminUserID), operator.ID)
	group := mustCreateGroup(t, client, &service.Group{Name: "owner-" + uuid.NewString()})
	legacy := mustCreateAccount(t, client, &service.Account{Name: "legacy"})
	mustBindAccountToGroup(t, client, legacy.ID, group.ID, 1)

	cfg := &config.Config{JWT: config.JWTConfig{Secret: uuid.NewString(), ExpireHour: 1}}
	auth := service.NewAuthService(nil, nil, nil, nil, cfg, nil, nil, nil, nil, nil, nil, nil, nil)
	adminSvc := service.NewAdminService(cfg, nil, groups, accounts, nil, nil, nil, nil, nil, nil, nil, nil, nil, client, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	usage := service.NewAccountUsageService(accounts, logs, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := admin.NewAccountHandler(adminSvc, nil, nil, nil, nil, nil, nil, usage, nil, nil, nil, nil, nil, nil)
	router := gin.New()
	api := router.Group("/api/v1/admin/accounts")
	api.Use(middleware.NewMainSiteOnlyMiddleware(), gin.HandlerFunc(middleware.NewAdminAuthMiddleware(auth, users, nil, nil, cfg)))
	api.POST("", h.Create)
	api.POST("/:id/duplicate", h.Duplicate)
	api.GET("", h.List)
	api.POST("/cache-stats/batch", h.GetBatchCacheStats)
	api.GET("/group-cache-summary", h.GetGroupCacheSummary)

	type result struct {
		ID       int64
		Items    []struct{ ID int64 }
		Stats    map[int64]usagestats.AccountCacheStats
		Accounts []admin.GroupCacheSummaryAccount
		Summary  admin.GroupCacheSummaryAggregate
	}
	request := func(t *testing.T, userID int64, method, path string, payload any, status int) result {
		t.Helper()
		user, err := users.GetByIDForAuth(ctx, userID)
		require.NoError(t, err)
		token, err := auth.GenerateToken(ctx, user)
		require.NoError(t, err)
		body, err := json.Marshal(payload)
		require.NoError(t, err)
		req := httptest.NewRequestWithContext(ctx, method, "/api/v1/admin/accounts"+path, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		require.Equal(t, status, rec.Code, "%s %s", method, path)
		var envelope struct{ Data result }
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &envelope))
		return envelope.Data
	}
	create := func(id int64, name string) int64 {
		t.Helper()
		data := request(t, id, http.MethodPost, "", admin.CreateAccountRequest{
			Name: name, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey,
			Credentials: map[string]any{}, Concurrency: 1, Priority: 5, GroupIDs: []int64{group.ID},
		}, http.StatusOK)
		require.Positive(t, data.ID)
		return data.ID
	}
	cfg.Security.AccountPoolOwnerUserID = pool.ID
	source := create(pool.ID, "other")
	cfg.Security.AccountPoolOwnerUserID = 0
	active := create(operator.ID, "active")
	copied := request(t, operator.ID, http.MethodPost, fmt.Sprintf("/%d/duplicate", source), nil, http.StatusOK).ID
	require.Positive(t, copied)
	cfg.Security.AccountPoolOwnerUserID = pool.ID
	idle := create(operator.ID, "idle")
	for id, owner := range map[int64]*int64{
		source: &pool.ID, legacy.ID: nil,
		active: &operator.ID, copied: &operator.ID, idle: &operator.ID,
	} {
		var stored sql.NullInt64
		require.NoError(t, scanSingleRow(ctx, tx, "SELECT created_by FROM accounts WHERE id = $1", []any{id}, &stored))
		assert.Equal(t, owner, sqlNullInt64Ptr(stored), "stored owner of %d", id)
		got, err := accounts.GetByID(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, owner, got.CreatedBy, "scanned owner of %d", id)
	}
	t.Logf("pool user %d, operator %d, source %d, created %d, copy %d, idle %d, legacy %d", pool.ID, operator.ID, source, active, copied, idle, legacy.ID)
	request(t, operator.ID, http.MethodPost, fmt.Sprintf("/%d/duplicate", source), nil, http.StatusNotFound)

	// Even an owned subsite account is excluded from main-site statistics.
	var subsiteID int64
	require.NoError(t, scanSingleRow(ctx, tx, "INSERT INTO subsites (owner_user_id) VALUES ($1) RETURNING id", []any{operator.ID}, &subsiteID))
	subsite := &service.Account{Name: "subsite", Platform: group.Platform, Type: service.AccountTypeAPIKey, Status: service.StatusActive, SubsiteID: &subsiteID}
	require.NoError(t, accounts.Create(service.WithAccountOwnerScope(ctx, operator.ID, pool.ID), subsite))
	require.Equal(t, &operator.ID, subsite.CreatedBy)

	key := mustCreateApiKey(t, client, &service.APIKey{UserID: operator.ID})
	for _, row := range []struct {
		accountID   int64
		input, read int
	}{
		{active, 25, 75}, {copied, 50, 0}, {source, 0, 100},
	} {
		inserted, err := logs.Create(ctx, &service.UsageLog{
			UserID: operator.ID, APIKeyID: key.ID, AccountID: row.accountID, GroupID: &group.ID,
			Model: "fixture", InputTokens: row.input, CacheReadTokens: row.read, CreatedAt: time.Now(),
		})
		require.NoError(t, err)
		require.True(t, inserted)
	}
	own := []int64{active, copied, idle}
	mixed := []int64{active, copied, idle, source, legacy.ID}
	for _, tc := range []struct {
		name            string
		poolID, userID  int64
		listed, visible []int64
		rate            float64
	}{
		{"default", 0, operator.ID, mixed, own, 0.5},
		{"configured", pool.ID, operator.ID, own, own, 0.5},
		{"pool owner", pool.ID, pool.ID, mixed, mixed, 0.7},
	} {
		cfg.Security.AccountPoolOwnerUserID = tc.poolID
		list := request(t, tc.userID, http.MethodGet, fmt.Sprintf("?group=%d", group.ID), nil, http.StatusOK)
		var ids []int64
		for _, item := range list.Items {
			ids = append(ids, item.ID)
		}
		require.ElementsMatch(t, tc.listed, ids, tc.name)
		for _, window := range []int{5, 15, 60} {
			t.Run(fmt.Sprintf("%s/%dm", tc.name, window), func(t *testing.T) {
				payload := admin.BatchCacheStatsRequest{AccountIDs: append(ids, subsite.ID), WindowMinutes: window}
				batch := request(t, tc.userID, http.MethodPost, "/cache-stats/batch", payload, http.StatusOK)
				require.Len(t, batch.Stats, len(tc.visible))
				for _, id := range tc.visible {
					require.Contains(t, batch.Stats, id)
				}
				require.Equal(t, new(0.75), batch.Stats[active].CacheRate)
				require.Equal(t, new(0.0), batch.Stats[copied].CacheRate)
				require.Equal(t, new(0.0), batch.Stats[copied].RequestHitRate)
				require.EqualValues(t, 1, batch.Stats[copied].Requests)
				require.Nil(t, batch.Stats[idle].CacheRate)
				require.Nil(t, batch.Stats[idle].RequestHitRate)
				require.Zero(t, batch.Stats[idle].Requests)
				path := fmt.Sprintf("/group-cache-summary?group_id=%d&window_minutes=%d", group.ID, window)
				groupData := request(t, tc.userID, http.MethodGet, path, nil, http.StatusOK)
				require.Equal(t, len(tc.visible), groupData.Summary.TotalAccounts)
				require.Equal(t, &tc.rate, groupData.Summary.CacheRate)
				var groupAccountIDs []int64
				for _, item := range groupData.Accounts {
					groupAccountIDs = append(groupAccountIDs, item.AccountID)
					require.Equal(t, batch.Stats[item.AccountID].CacheRate, item.CacheRate)
					require.Equal(t, batch.Stats[item.AccountID].Requests, item.Requests)
				}
				require.ElementsMatch(t, tc.visible, groupAccountIDs)
				t.Logf("list %v, cache and group %v, group rate %.1f%%", ids, groupAccountIDs, 100*tc.rate)
			})
		}
	}
	cfg.Security.AccountPoolOwnerUserID = pool.ID
	request(t, operator.ID, http.MethodPost, "/cache-stats/batch", admin.BatchCacheStatsRequest{AccountIDs: mixed}, http.StatusNotFound)
}

func TestAccountOwnerFallbackBoundaries(t *testing.T) {
	ctx := t.Context()
	tx := testEntTx(t)
	client := tx.Client()
	repo := newAccountRepositoryWithSQL(client, tx, nil)
	user := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	other := mustCreateUser(t, client, &service.User{Role: service.RoleAdmin})
	var subsiteID int64
	require.NoError(t, scanSingleRow(ctx, tx, "INSERT INTO subsites (owner_user_id) VALUES ($1) RETURNING id", []any{user.ID}, &subsiteID))
	actor := service.WithActorScope(ctx, service.AccountOwnerActorScope(user.ID, nil))
	for _, tc := range []struct {
		name      string
		ctx       context.Context
		subsiteID *int64
		want      *int64
	}{
		{"background", ctx, nil, nil},
		{"scoped key", service.WithActorScope(ctx, service.ScopedAdminKeyActorScope(user.ID)), nil, nil},
		{"subsite owner", service.WithActorScope(ctx, service.SubsiteOwnerActorScope(user.ID, subsiteID)), &subsiteID, nil},
		{"main actor on subsite account", actor, &subsiteID, nil},
		{"explicit scope wins", service.WithAccountOwnerScope(actor, other.ID, user.ID), nil, &other.ID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			account := &service.Account{Name: tc.name, Platform: service.PlatformAnthropic, Type: service.AccountTypeAPIKey, Status: service.StatusActive, SubsiteID: tc.subsiteID}
			require.NoError(t, repo.Create(tc.ctx, account))
			got, err := repo.GetByID(ctx, account.ID)
			require.NoError(t, err)
			require.Equal(t, tc.want, got.CreatedBy)
			require.Equal(t, tc.subsiteID, got.SubsiteID)
		})
	}
}
