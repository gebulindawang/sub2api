package service

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestOpenAIGatewayRecordUsage_EmptyResponsesDisconnectHonorsZeroOutputPolicy(t *testing.T) {
	for _, tc := range []struct {
		name          string
		extra         map[string]any
		wantUsageRows int
		wantCharged   bool
	}{
		{
			name:          "built-in_default_stays_free_without_usage_row",
			wantUsageRows: 0,
		},
		{
			name: "waive_always_opts_into_zero_cost_audit_row",
			extra: map[string]any{
				AccountExtraZeroOutputClientCancelPolicy: string(ZeroOutputPolicyWaiveAlways),
			},
			wantUsageRows: 1,
		},
		{
			name: "bill_always_opts_into_billing",
			extra: map[string]any{
				AccountExtraZeroOutputClientCancelPolicy: string(ZeroOutputPolicyBillAlways),
			},
			wantUsageRows: 1,
			wantCharged:   true,
		},
		{
			name: "explicit_bill_after_accepted_opts_into_policy_engine",
			extra: map[string]any{
				AccountExtraZeroOutputClientCancelPolicy: string(ZeroOutputPolicyBillAfterAccepted),
			},
			wantUsageRows: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			usageRepo := &openAIRecordUsageLogRepoStub{inserted: true}
			billingRepo := &openAIRecordUsageBillingRepoStub{result: &UsageBillingApplyResult{Applied: true}}
			svc := newOpenAIRecordUsageServiceWithBillingRepoForTest(
				usageRepo, billingRepo, &openAIRecordUsageUserRepoStub{}, &openAIRecordUsageSubRepoStub{}, nil,
			)
			result := &OpenAIForwardResult{
				RequestID:        "resp_empty_disconnect",
				Model:            "gpt-5.1",
				ClientDisconnect: true,
				Usage: OpenAIUsage{
					InputTokens:          100,
					estimatedInputTokens: 100,
					CacheReadEstimated:   true,
				},
			}
			err := svc.RecordUsage(context.Background(), &OpenAIRecordUsageInput{
				Result:          result,
				APIKey:          &APIKey{ID: 1000, Group: &Group{RateMultiplier: 1}},
				User:            &User{ID: 2000},
				Account:         &Account{ID: 3000, Type: AccountTypeAPIKey, Extra: tc.extra},
				InboundEndpoint: "/v1/responses",
			})
			require.NoError(t, err)
			require.Equal(t, tc.wantUsageRows, usageRepo.calls)
			if tc.wantUsageRows == 0 {
				require.Zero(t, billingRepo.calls)
				return
			}
			require.NotNil(t, usageRepo.lastLog)
			require.NotNil(t, billingRepo.lastCmd)
			if tc.wantCharged {
				require.Positive(t, billingRepo.lastCmd.BalanceCost)
				require.Positive(t, usageRepo.lastLog.ActualCost)
			} else {
				require.Zero(t, billingRepo.lastCmd.BalanceCost)
				require.Zero(t, usageRepo.lastLog.ActualCost)
			}
		})
	}
}
