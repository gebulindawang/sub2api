//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/pkg/tlsfingerprint"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type responsesDisconnectBillingUpstream struct {
	service.HTTPUpstream
	cancel        context.CancelFunc
	beforeHeaders bool
	calls         int
}

func (u *responsesDisconnectBillingUpstream) Do(_ *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	if u.beforeHeaders {
		u.cancel()
		return nil, context.Canceled
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}, "X-Request-Id": {"empty-responses-stream"}},
		Body:       io.NopCloser(u),
	}, nil
}

func (u *responsesDisconnectBillingUpstream) Read([]byte) (int, error) {
	u.cancel()
	return 0, context.Canceled
}

func (u *responsesDisconnectBillingUpstream) DoWithTLS(req *http.Request, proxy string, accountID int64, concurrency int, _ *tlsfingerprint.Profile) (*http.Response, error) {
	return u.Do(req, proxy, accountID, concurrency)
}

func TestOpenAIResponses_EmptyDisconnectBillingRefundsHold(t *testing.T) {
	gin.SetMode(gin.TestMode)
	for _, tc := range []struct {
		name          string
		beforeHeaders bool
	}{
		{name: "before upstream headers", beforeHeaders: true},
		{name: "after upstream headers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			const userID, keyID, startingBalance = 1709, 1809, 100
			groupID := int64(4209)
			group := &service.Group{ID: groupID, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 1}
			account := service.Account{
				ID: 9909, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive,
				Schedulable: true, Concurrency: 1, GroupIDs: []int64{groupID},
				Credentials: map[string]any{"api_key": "synthetic", "base_url": "https://example.invalid"},
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			upstream := &responsesDisconnectBillingUpstream{cancel: cancel, beforeHeaders: tc.beforeHeaders}
			cfg, _, pricing := newPreauthTestPricingService(t, "")
			ledger := newPreauthEntrypointsLedger(userID, startingBalance)
			logs := &preauthEntrypointsUsageLogRepo{}
			billingCache := service.NewBillingCacheService(&preauthEntrypointsBillingCache{l: ledger}, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billingCache.Stop)
			gateway := service.NewOpenAIGatewayService(
				&openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{account}},
				logs, ledger, nil, nil, nil, nil, cfg, nil, nil, pricing, nil, billingCache, upstream,
				&service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil,
			)
			t.Cleanup(gateway.StopOpenAICodexTicketHarvester)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billingCache,
				service.NewAPIKeyService(nil, nil, nil, nil, nil, nil, cfg), nil, nil, nil, nil, cfg)
			h.balancePreauthorizer = newPreauthTestService(t, cfg, pricing, ledger)
			key := &service.APIKey{ID: keyID, UserID: userID, GroupID: &groupID, Group: group, Status: service.StatusActive,
				User: &service.User{ID: userID, Status: service.StatusActive, Balance: startingBalance, Concurrency: 2}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", strings.NewReader(`{"model":"gpt-5.1","stream":true,"input":"hello"}`)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), key)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID, Concurrency: 2})

			h.Responses(c)

			require.Equal(t, 1, upstream.calls, rec.Body.String())
			require.Empty(t, logs.snapshot())
			require.Zero(t, ledger.applyCalls)
			require.Len(t, ledger.refundedSnapshot(), 1)
			require.Zero(t, ledger.activeHoldCount())
			require.Equal(t, float64(startingBalance), ledger.balance(userID))
		})
	}
}
