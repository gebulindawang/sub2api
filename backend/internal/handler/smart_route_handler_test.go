//go:build unit

package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

type smartRouteHandlerSnapshot struct{ fakeSchedulerCache }

func (s *smartRouteHandlerSnapshot) GetSnapshot(_ context.Context, bucket service.SchedulerBucket) ([]*service.Account, bool, error) {
	accounts := make([]*service.Account, 0)
	for _, account := range s.accounts {
		for _, groupID := range account.GroupIDs {
			if groupID == bucket.GroupID && account.Platform == bucket.Platform {
				accounts = append(accounts, account)
			}
		}
	}
	return accounts, true, nil
}

type smartRouteHandlerGroups struct {
	service.GroupRepository
	groups map[int64]*service.Group
}

func (r smartRouteHandlerGroups) GetByIDLite(_ context.Context, id int64) (*service.Group, error) {
	return r.groups[id], nil
}

type smartRouteHandlerUsage struct {
	service.UsageLogRepository
	logs chan *service.UsageLog
}

func (r smartRouteHandlerUsage) Create(_ context.Context, usage *service.UsageLog) (bool, error) {
	r.logs <- usage
	return true, nil
}

type smartRouteHandlerBilling struct{ service.UsageBillingRepository }

func (smartRouteHandlerBilling) Apply(context.Context, *service.UsageBillingCommand) (*service.UsageBillingApplyResult, error) {
	return &service.UsageBillingApplyResult{Applied: true}, nil
}

type smartRouteHandlerUpstream struct {
	service.HTTPUpstream
	groupID int64
	tier    string
	model   string
	effort  string
	calls   int
}

func (u *smartRouteHandlerUpstream) Do(req *http.Request, _ string, _ int64, _ int) (*http.Response, error) {
	u.calls++
	group, ok := req.Context().Value(ctxkey.Group).(*service.Group)
	if !ok {
		return nil, errors.New("forwarded request is missing its group")
	}
	u.groupID = group.ID
	body, err := io.ReadAll(req.Body)
	if err != nil {
		return nil, err
	}
	u.tier, u.model = gjson.GetBytes(body, "service_tier").String(), gjson.GetBytes(body, "model").String()
	u.effort = gjson.GetBytes(body, "reasoning.effort").String()
	response := `{"id":"resp_route_test","object":"response","status":"completed","model":"gpt-5.1","output":[{"id":"msg_1","type":"message","role":"assistant","status":"completed","content":[{"type":"output_text","text":"hello"}]}],"usage":{"input_tokens":1000,"output_tokens":10,"total_tokens":1010,"input_tokens_details":{"cached_tokens":600}}}`
	contentType := "application/json"
	if gjson.GetBytes(body, "stream").Bool() {
		contentType = "text/event-stream"
		response = "event: response.completed\ndata: {\"type\":\"response.completed\",\"sequence_number\":1,\"response\":" + response + "}\n\n"
	}
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {contentType}}, Body: io.NopCloser(strings.NewReader(response))}, nil
}

func TestSmartRouteHandlerFallbackUpdatesForwardingAndUsage(t *testing.T) {
	for _, endpoint := range []string{"responses", "chat/completions", "messages"} {
		t.Run(endpoint, func(t *testing.T) {
			primary := &service.Group{ID: 9, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 1, ForceOpenAIFast: true, FreeOpenAIFast: true}
			backup := &service.Group{ID: 17, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 2}
			if endpoint == "messages" {
				primary.MaxReasoningEffort, backup.MaxReasoningEffort = "low", "medium"
			}
			for _, group := range []*service.Group{primary, backup} {
				group.AllowMessagesDispatch = true
				// /v1/messages 打到 OpenAI 上游要跨协议转换，本用例验证的是
				// 智能路由回退链路，显式打开该分组的跨协议转换开关。
				group.CrossProtocolConversionEnabled = true
				group.ModelAllowlist = service.GroupModelsListConfig{Enabled: true, Models: []string{"gpt-5.1"}}
			}
			account := service.Account{ID: 1, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, GroupIDs: []int64{backup.ID}, Credentials: map[string]any{
				"api_key": "synthetic-route-test", "base_url": "https://upstream.invalid/v1", "api_protocol": service.APIProtocolResponses,
				"model_mapping": map[string]any{"gpt-5.1": "gpt-5.1"},
			}}
			cfg := &config.Config{RunMode: config.RunModeStandard}
			cfg.Default.RateMultiplier = 1
			accountRepo := openAIImagesFailoverAccountRepo{accounts: []service.Account{account}}
			snapshot := service.NewSchedulerSnapshotService(&smartRouteHandlerSnapshot{fakeSchedulerCache{accounts: []*service.Account{&account}}}, nil, accountRepo,
				smartRouteHandlerGroups{groups: map[int64]*service.Group{9: primary, 17: backup}}, cfg)
			for _, id := range []int64{9, 17} {
				_, err := snapshot.GetGroupByIDLite(context.Background(), id)
				require.NoError(t, err)
			}
			// Only eligibility storage is bypassed; routing, forwarding and usage
			// settlement below are the production handlers and services.
			billingCache := service.NewBillingCacheService(nil, nil, nil, nil, nil, nil, &config.Config{RunMode: config.RunModeSimple}, nil)
			t.Cleanup(billingCache.Stop)
			usage := smartRouteHandlerUsage{logs: make(chan *service.UsageLog, 1)}
			upstream := &smartRouteHandlerUpstream{}
			gateway := service.NewOpenAIGatewayService(accountRepo, usage, smartRouteHandlerBilling{}, nil, nil, nil, nil, cfg, snapshot, nil,
				service.NewBillingService(cfg, nil), nil, billingCache, upstream, &service.DeferredService{}, nil, nil, nil, nil, nil, nil, nil)
			h := NewOpenAIGatewayHandler(gateway, service.NewConcurrencyService(nil), billingCache, &service.APIKeyService{}, nil, nil, nil, nil, cfg)
			key := &service.APIKey{ID: 7, UserID: 42, User: &service.User{ID: 42, Status: service.StatusActive}, GroupID: &primary.ID, Group: primary, RouteGroupIDs: []int64{9, 17}}
			body := `{"model":"gpt-5.1","stream":false,"input":"hello"}`
			if endpoint != "responses" {
				body = `{"model":"gpt-5.1","stream":false,"max_tokens":64,"messages":[{"role":"user","content":"hello"}]}`
			}
			if endpoint == "messages" {
				body = `{"model":"gpt-5.1","stream":false,"max_tokens":64,"output_config":{"effort":"high"},"messages":[{"role":"user","content":"hello"}]}`
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			ctx := context.WithValue(context.Background(), ctxkey.Group, primary)
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, bytes.NewBufferString(body)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), key)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: 42, Concurrency: 0})
			switch endpoint {
			case "responses":
				h.Responses(c)
			case "chat/completions":
				h.ChatCompletions(c)
			case "messages":
				h.Messages(c)
			}
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), "hello")
			require.Equal(t, 1, upstream.calls)
			require.Equal(t, backup.ID, upstream.groupID)
			require.Empty(t, upstream.tier, "primary's forced Fast must not leak into fallback")
			require.Equal(t, "gpt-5.1", upstream.model)
			if endpoint == "messages" {
				require.Equal(t, "medium", upstream.effort, "the fallback's reasoning policy must replace the primary policy")
			}
			select {
			case recorded := <-usage.logs:
				require.Equal(t, backup.ID, *recorded.GroupID)
				require.Equal(t, 2.0, recorded.RateMultiplier)
				require.Equal(t, 600, recorded.CacheReadTokens)
				require.Equal(t, 400, recorded.InputTokens)
			case <-time.After(3 * time.Second):
				t.Fatal("usage record was not submitted")
			}
		})
	}
}

type retainedRouteUpstream struct {
	service.HTTPUpstream
	attempts []int64
	cyber    bool
	compat   bool
}

func (u *retainedRouteUpstream) Do(_ *http.Request, _ string, accountID int64, _ int) (*http.Response, error) {
	u.attempts = append(u.attempts, accountID)
	if accountID == 102 && u.cyber && !u.compat {
		return &http.Response{
			StatusCode: http.StatusBadRequest,
			Header:     http.Header{"Content-Type": {"application/json"}},
			Body:       io.NopCloser(strings.NewReader(`{"error":{"code":"cyber_policy","message":"synthetic policy rejection"}}`)),
		}, nil
	}
	frame := `data: {"type":"response.created","response":{"id":"resp_partial","model":"gpt-5.1","status":"in_progress","output":[],"usage":{"input_tokens":13,"output_tokens":0}}}`
	if u.compat {
		// A created frame already flushes a downstream header in the compatibility adapters.
		frame = `data: {"type":"response.in_progress","response":{"id":"resp_partial","status":"in_progress","output":[]}}`
	}
	if accountID == 102 {
		frame = `data: {"type":"response.completed","response":{"id":"resp_success","model":"gpt-5.1","status":"completed","usage":{"input_tokens":20,"output_tokens":5}}}`
		if u.cyber {
			frame = `data: {"type":"response.failed","response":{"id":"resp_refused","model":"gpt-5.1","status":"failed","error":{"code":"cyber_policy","message":"synthetic policy rejection"},"usage":{"input_tokens":20,"output_tokens":5}}}`
		}
	}
	return &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": {"text/event-stream"}},
		Body:       io.NopCloser(strings.NewReader(frame + "\n\n")),
	}, nil
}

func TestSmartRouteRetainedUsageBindsOnlyTheBilledAttempt(t *testing.T) {
	for _, tc := range []struct {
		name               string
		blocked            bool
		rejectPrice        bool
		subscription       bool
		backupSubscription bool
		cyber              bool
		skipStandalone     bool
		endpoint           string
	}{
		{name: "backup slot unavailable", blocked: true},
		{name: "backup rejected after pricing", rejectPrice: true},
		{name: "subscription to unavailable balance route", blocked: true, subscription: true},
		{name: "backup succeeds"},
		{name: "subscription to successful balance route", subscription: true},
		{name: "cyber balance to balance", cyber: true},
		{name: "cyber subscription to balance", cyber: true, subscription: true},
		{name: "cyber balance to subscription", cyber: true, backupSubscription: true},
		{name: "cyber standalone skipped", cyber: true, skipStandalone: true},
		{name: "cyber standalone skipped after subscription to balance", cyber: true, skipStandalone: true, subscription: true},
		{name: "chat cyber balance to balance", cyber: true, endpoint: "chat/completions"},
		{name: "chat cyber subscription to balance", cyber: true, subscription: true, endpoint: "chat/completions"},
		{name: "messages cyber subscription to balance", cyber: true, subscription: true, endpoint: "messages"},
		{name: "messages cyber balance to subscription", cyber: true, backupSubscription: true, endpoint: "messages"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			primary := &service.Group{ID: 9, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 1}
			backup := &service.Group{ID: 17, Platform: service.PlatformOpenAI, Status: service.StatusActive, Hydrated: true, RateMultiplier: 3}
			if tc.subscription {
				primary.SubscriptionType = service.SubscriptionTypeSubscription
			}
			if tc.backupSubscription {
				backup.SubscriptionType = service.SubscriptionTypeSubscription
			}
			accountFor := func(id int64, group *service.Group) service.Account {
				group.AllowMessagesDispatch = true
				group.CrossProtocolConversionEnabled = true
				group.ModelAllowlist = service.GroupModelsListConfig{Enabled: true, Models: []string{"gpt-5.1"}}
				return service.Account{ID: id, Platform: service.PlatformOpenAI, Type: service.AccountTypeAPIKey, Status: service.StatusActive, Schedulable: true, Concurrency: 2, GroupIDs: []int64{group.ID}, Credentials: map[string]any{
					"api_key": "synthetic-route-test", "base_url": "https://upstream.invalid/v1", "api_protocol": service.APIProtocolResponses,
					"model_mapping": map[string]any{"gpt-5.1": "gpt-5.1"},
				}}
			}
			a, b := accountFor(101, primary), accountFor(102, backup)
			cfg, pricingSvc, pricing := newPreauthTestPricingService(t, `{"gpt-5.1":{"litellm_provider":"openai","mode":"chat","input_cost_per_token":0.0001,"output_cost_per_token":0.0002}}`)
			t.Cleanup(pricingSvc.Stop)
			cfg.Gateway.MaxAccountSwitches = 3
			var settings *service.SettingService
			if tc.rejectPrice {
				// Only the selected backup account maps the request to an unpriced upstream model.
				b.Credentials["model_mapping"] = map[string]any{"gpt-5.1": "unpriced-route-test"}
				settings = service.NewSettingService(&oauthPendingFlowSettingRepoStub{values: map[string]string{
					service.SettingKeyBillingPricingGuardSettings: `{"mode":"reject","fallback_policy":"strict"}`,
				}}, cfg)
			}
			channels := service.NewChannelService(&openAIWSUsageHandlerChannelRepoStub{
				channels: []service.Channel{
					{ID: 51, Status: service.StatusActive, GroupIDs: []int64{primary.ID}, BillingModelSource: service.BillingModelSourceRequested},
					{ID: 52, Status: service.StatusActive, GroupIDs: []int64{backup.ID}, BillingModelSource: service.BillingModelSourceUpstream},
				},
				groupPlatforms: map[int64]string{primary.ID: primary.Platform, backup.ID: backup.Platform},
			}, nil, nil, nil, nil)
			repo := openAIImagesFailoverAccountRepo{accounts: []service.Account{a, b}}
			snapshot := service.NewSchedulerSnapshotService(&smartRouteHandlerSnapshot{fakeSchedulerCache{accounts: []*service.Account{&a, &b}}}, nil, repo,
				smartRouteHandlerGroups{groups: map[int64]*service.Group{primary.ID: primary, backup.ID: backup}}, cfg)
			for _, id := range []int64{primary.ID, backup.ID} {
				_, err := snapshot.GetGroupByIDLite(context.Background(), id)
				require.NoError(t, err)
				channel, err := channels.GetChannelForGroup(context.Background(), id)
				require.NoError(t, err)
				require.NotNil(t, channel)
			}
			const userID, balance = 42, 100.0
			ledger := newPreauthEntrypointsLedger(userID, balance)
			usage := &preauthEntrypointsUsageLogRepo{}
			billing := service.NewBillingCacheService(&preauthEntrypointsBillingCache{l: ledger}, nil, nil, nil, nil, nil, cfg, nil)
			t.Cleanup(billing.Stop)
			upstream := &retainedRouteUpstream{cyber: tc.cyber, compat: tc.endpoint != ""}
			concurrency := service.NewConcurrencyService(&concurrencyCacheMock{
				acquireUserSlotFn: func(context.Context, int64, int, string) (bool, error) { return true, nil },
				acquireAccountSlotFn: func(_ context.Context, id int64, _ int, _ string) (bool, error) {
					return id != b.ID || !tc.blocked, nil
				},
			})
			subs := &usageActiveSubRepo{subs: map[[2]int64]*service.UserSubscription{
				{userID, backup.ID}: {ID: 902, UserID: userID, GroupID: backup.ID, Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)},
			}}
			gateway := service.NewOpenAIGatewayService(repo, usage, ledger, nil, subs, nil, nil, cfg, snapshot, concurrency,
				pricing, nil, billing, upstream, &service.DeferredService{}, nil, nil, nil, channels, nil, settings, nil)
			// Isolate the intentional EOFs so three failures cannot cool the primary group in another case.
			gateway.SetRouteGroupHealthTracker(service.NewRouteGroupHealthTracker())
			t.Cleanup(gateway.StopOpenAICodexTicketHarvester)
			pool := service.NewUsageRecordWorkerPoolWithOptions(service.UsageRecordWorkerPoolOptions{WorkerCount: 1, QueueSize: 4, TaskTimeout: 5 * time.Second})
			t.Cleanup(pool.Stop)
			h := NewOpenAIGatewayHandler(gateway, concurrency, billing, &service.APIKeyService{}, pool, nil, nil, nil, cfg)
			h.balancePreauthorizer = newPreauthTestService(t, cfg, pricing, ledger)
			key := &service.APIKey{ID: 7, UserID: userID, User: &service.User{ID: userID, Status: service.StatusActive, Balance: balance}, GroupID: &primary.ID, Group: primary, RouteGroupIDs: []int64{primary.ID, backup.ID}}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			ctx := context.WithValue(context.Background(), ctxkey.Group, primary)
			endpoint, forward := "responses", h.Responses
			body := `{"model":"gpt-5.1","stream":true,"input":"hello"}`
			if tc.endpoint != "" {
				endpoint = tc.endpoint
				body = `{"model":"gpt-5.1","stream":true,"max_tokens":64,"messages":[{"role":"user","content":"hello"}]}`
				forward = h.ChatCompletions
				if endpoint == "messages" {
					forward = h.Messages
				}
			}
			c.Request = httptest.NewRequest(http.MethodPost, "/v1/"+endpoint, strings.NewReader(body)).WithContext(ctx)
			c.Request.Header.Set("Content-Type", "application/json")
			c.Set(string(middleware.ContextKeyAPIKey), key)
			c.Set(string(middleware.ContextKeyUser), middleware.AuthSubject{UserID: userID, Concurrency: 2})
			if tc.subscription {
				c.Set(string(middleware.ContextKeySubscription), &service.UserSubscription{ID: 901, UserID: userID, GroupID: primary.ID, Status: service.SubscriptionStatusActive, ExpiresAt: time.Now().Add(time.Hour)})
			}
			if tc.skipStandalone {
				c.Set(cyberPolicyRecordedKey, true)
			}
			forward(c)
			pool.Stop()
			if tc.cyber {
				require.NotNil(t, service.GetOpsCyberPolicy(c), rec.Body.String())
				if !upstream.compat {
					require.Equal(t, http.StatusBadRequest, rec.Code, rec.Body.String())
				}
			}
			selected, ok := middleware.GetAPIKeyFromContext(c)
			require.True(t, ok)
			require.NotNil(t, selected.GroupID)
			require.Equal(t, backup.ID, *selected.GroupID, rec.Body.String())
			recorded := usage.snapshot()
			require.Equal(t, uint64(1), pool.Stats().SubmittedTasks, "attempts=%v applies=%d logs=%d", upstream.attempts, ledger.applyCalls, len(recorded))
			require.Len(t, recorded, 1, rec.Body.String())
			log := recorded[0]
			require.NotNil(t, log.GroupID)
			require.NotNil(t, log.ChannelID)
			require.Equal(t, 1, ledger.applyCalls)
			require.Zero(t, ledger.activeHoldCount())
			if tc.rejectPrice {
				require.Equal(t, http.StatusServiceUnavailable, rec.Code, rec.Body.String())
				require.Contains(t, rec.Body.String(), "model_pricing_unavailable")
			}
			billPrimary := tc.blocked || tc.rejectPrice || tc.skipStandalone
			if billPrimary {
				if tc.skipStandalone {
					require.Equal(t, []int64{a.ID, b.ID}, upstream.attempts)
				} else {
					require.Equal(t, []int64{a.ID}, upstream.attempts)
				}
				require.Equal(t, primary.ID, *log.GroupID)
				require.Equal(t, int64(51), *log.ChannelID)
				require.Equal(t, primary.RateMultiplier, log.RateMultiplier)
				require.Equal(t, a.ID, log.AccountID)
				require.Equal(t, 13, log.InputTokens)
				require.Zero(t, log.OutputTokens)
				require.InDelta(t, 13*0.0001, log.ActualCost, 1e-8)
			} else {
				require.Equal(t, []int64{a.ID, b.ID}, upstream.attempts)
				if tc.cyber {
					require.Equal(t, service.RequestTypeCyberBlocked, log.RequestType)
				} else {
					require.Equal(t, http.StatusOK, rec.Code)
				}
				require.Equal(t, backup.ID, *log.GroupID)
				require.Equal(t, int64(52), *log.ChannelID)
				require.Equal(t, backup.RateMultiplier, log.RateMultiplier)
				require.Equal(t, b.ID, log.AccountID)
				if tc.cyber && !upstream.compat {
					require.Zero(t, log.InputTokens)
					require.Zero(t, log.OutputTokens)
					require.Zero(t, log.ActualCost)
				} else {
					require.Equal(t, 20, log.InputTokens)
					require.Equal(t, 5, log.OutputTokens)
					require.InDelta(t, (20*0.0001+5*0.0002)*3, log.ActualCost, 1e-8)
				}
			}
			if (tc.subscription && billPrimary) || (tc.backupSubscription && !billPrimary) {
				require.NotNil(t, log.SubscriptionID)
				if billPrimary {
					require.Equal(t, int64(901), *log.SubscriptionID)
				} else {
					require.Equal(t, int64(902), *log.SubscriptionID)
				}
				require.Len(t, ledger.refundedSnapshot(), 1)
				require.Empty(t, ledger.finalizedSnapshot())
				require.Equal(t, balance, ledger.balance(userID))
			} else {
				require.Nil(t, log.SubscriptionID)
				if log.ActualCost == 0 {
					require.Len(t, ledger.refundedSnapshot(), 1)
					require.Empty(t, ledger.finalizedSnapshot())
				} else {
					require.Len(t, ledger.finalizedSnapshot(), 1)
					require.Empty(t, ledger.refundedSnapshot())
				}
				require.InDelta(t, balance-log.ActualCost, ledger.balance(userID), 1e-8)
			}
		})
	}
}
