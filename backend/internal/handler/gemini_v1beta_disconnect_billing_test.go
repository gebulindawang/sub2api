//go:build unit

package handler

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/internal/testutil"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type geminiDisconnectAfterFailoverUpstream struct {
	service.HTTPUpstream
	attempts     []int64
	cancel       context.CancelFunc
	afterHeaders bool
}

type geminiDisconnectOnRead struct {
	cancel context.CancelFunc
}

func (r geminiDisconnectOnRead) Read([]byte) (int, error) {
	r.cancel()
	return 0, context.Canceled
}

func (u *geminiDisconnectAfterFailoverUpstream) Do(req *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.attempts = append(u.attempts, accountID)
	if len(u.attempts) == 1 {
		return &http.Response{
			StatusCode: http.StatusTooManyRequests,
			Header:     http.Header{"X-Request-Id": {"rate-limited-attempt"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":429,"status":"RESOURCE_EXHAUSTED","message":"Rate limited"}}`)),
		}, nil
	}
	if u.afterHeaders {
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": {"text/event-stream"}},
			Body:       io.NopCloser(geminiDisconnectOnRead{cancel: u.cancel}),
		}, nil
	}
	u.cancel()
	return nil, req.Context().Err()
}

func TestGeminiV1BetaModels_CancelWithoutOutputAfterFailoverRefundsHold(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Run("before headers", func(t *testing.T) {
		testGeminiV1BetaCancelRefund(t, false)
	})
	t.Run("after headers", func(t *testing.T) {
		testGeminiV1BetaCancelRefund(t, true)
	})
}

func testGeminiV1BetaCancelRefund(t *testing.T, afterHeaders bool) {
	t.Helper()
	const userID, keyID, startingBalance = 9803, 9802, 100
	group := &service.Group{ID: 9800, Hydrated: true, Platform: service.PlatformGemini, Status: service.StatusActive, RateMultiplier: 1}
	first := &service.Account{
		ID: 9801, Platform: service.PlatformGemini, Type: service.AccountTypeAPIKey,
		Status: service.StatusActive, Schedulable: true, Concurrency: 1, Priority: 1,
		GroupIDs: []int64{group.ID}, AccountGroups: []service.AccountGroup{{AccountID: 9801, GroupID: group.ID}},
		Credentials: map[string]any{"api_key": "test-key", "base_url": "https://example.invalid", "api_protocol": "gemini"},
	}
	second := *first
	second.ID = 9804
	second.Priority = 2
	second.AccountGroups = []service.AccountGroup{{AccountID: second.ID, GroupID: group.ID}}

	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxkey.Group, group))
	defer cancel()
	upstream := &geminiDisconnectAfterFailoverUpstream{cancel: cancel, afterHeaders: afterHeaders}
	cache := &testutil.StubGatewayCache{}
	accounts := &openAIWSFailoverHandlerAccountRepoStub{accounts: []service.Account{*first, second}}
	snapshot := service.NewSchedulerSnapshotService(&fakeSchedulerCache{accounts: []*service.Account{first, &second}}, nil, nil, nil, nil)
	cfg, _, pricing := newPreauthTestPricingService(t, "")
	ledger := newPreauthEntrypointsLedger(userID, startingBalance)
	logs := &preauthEntrypointsUsageLogRepo{}
	billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil)
	t.Cleanup(billingCache.Stop)
	gateway := service.NewGatewayService(nil, &fakeGroupRepo{group: group}, logs, ledger, nil, nil, nil, cache, cfg,
		snapshot, nil, pricing, nil, billingCache, nil, upstream, &service.DeferredService{},
		nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
	h := &GatewayHandler{
		gatewayService: gateway, billingCacheService: billingCache, cfg: cfg,
		geminiCompatService:      service.NewGeminiMessagesCompatService(accounts, nil, cache, snapshot, nil, nil, upstream, nil, cfg),
		balancePreauthorizer:     newPreauthTestService(t, cfg, pricing, ledger),
		concurrencyHelper:        NewConcurrencyHelper(service.NewConcurrencyService(&fakeConcurrencyCache{}), SSEPingFormatClaude, 0),
		maxAccountSwitchesGemini: 1,
	}
	key := &service.APIKey{ID: keyID, UserID: userID, GroupID: &group.ID, Group: group, Status: service.StatusActive,
		User: &service.User{ID: userID, Status: service.StatusActive, Balance: startingBalance, Concurrency: 10}}
	const modelAction = "gemini-3.7-flash:streamGenerateContent"
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodPost, "/v1beta/models/"+modelAction,
		strings.NewReader(`{"contents":[{"role":"user","parts":[{"text":"test request"}]}]}`)).WithContext(ctx)
	c.Request.Header.Set("Content-Type", "application/json")
	c.Set(string(middleware.ContextKeyAPIKey), key)
	c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID, Concurrency: 10})
	c.Params = gin.Params{{Key: "modelAction", Value: modelAction}}

	h.GeminiV1BetaModels(c)

	require.Equal(t, []int64{first.ID, second.ID}, upstream.attempts)
	require.Empty(t, logs.snapshot())
	require.Zero(t, ledger.applyCalls, "neither attempt should debit a balance or quota")
	require.Len(t, ledger.refundedSnapshot(), 1)
	require.Zero(t, ledger.activeHoldCount())
	require.Equal(t, float64(startingBalance), ledger.balance(userID))
}
