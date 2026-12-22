package admin

import (
	"context"
	"net/http"
	"strconv"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/gin-gonic/gin"
)

// /admin/usage/stats scans usage_logs for endpoint dimensions, so keep the
// result warm long enough for the admin page's related requests to reuse it.
var usageStatsCache = newNamedSnapshotCache("usage-stats", reportCacheTTL)

type usageStatsCacheKeyData struct {
	RollupVersion         string `json:"rollup_version"`
	StartTime             string `json:"start_time"`
	EndTime               string `json:"end_time"`
	UserSubsiteID         int64  `json:"user_subsite_id,omitempty"`
	SelfOperatedSubsiteID int64  `json:"self_operated_subsite_id,omitempty"`
	PersonalOnly          bool   `json:"personal_only,omitempty"`
	OmitAccountCost       bool   `json:"omit_account_cost,omitempty"`
	ModelFilterSource     string `json:"model_filter_source,omitempty"`
	StatsScope            string `json:"stats_scope,omitempty"`
	TeamID                *int64 `json:"team_id,omitempty"`
	UserID                int64  `json:"user_id"`
	APIKeyID              int64  `json:"api_key_id"`
	AccountID             int64  `json:"account_id"`
	GroupID               int64  `json:"group_id"`
	Model                 string `json:"model"`
	BillingMode           string `json:"billing_mode"`
	RequestType           *int16 `json:"request_type"`
	Stream                *bool  `json:"stream"`
	NativeCompactionV2    *bool  `json:"native_compaction_v2"`
	BillingType           *int8  `json:"billing_type"`
	UpstreamModelMismatch *bool  `json:"upstream_model_mismatch"`
}

func usageStatsCacheKey(filters usagestats.UsageLogFilters) string {
	bucket := time.Minute
	if filters.StartTime != nil && filters.EndTime != nil && filters.EndTime.Sub(*filters.StartTime) > 24*time.Hour {
		bucket = 5 * time.Minute
	}
	if filters.ExactWindow {
		bucket = time.Nanosecond
	}
	start := ""
	if filters.StartTime != nil {
		start = filters.StartTime.UTC().Truncate(bucket).Format(time.RFC3339Nano)
	}
	end := ""
	if filters.EndTime != nil {
		end = filters.EndTime.UTC().Truncate(bucket).Format(time.RFC3339Nano)
	}
	return mustMarshalDashboardCacheKey(usageStatsCacheKeyData{
		RollupVersion:         reportCacheVersion(),
		StartTime:             start,
		EndTime:               end,
		UserSubsiteID:         filters.UserSubsiteID,
		SelfOperatedSubsiteID: filters.SelfOperatedSubsiteID,
		PersonalOnly:          filters.PersonalOnly,
		OmitAccountCost:       filters.OmitAccountCost,
		StatsScope:            filters.StatsScope,
		ModelFilterSource:     filters.ModelFilterSource,
		TeamID:                filters.TeamID,
		UserID:                filters.UserID,
		APIKeyID:              filters.APIKeyID,
		AccountID:             filters.AccountID,
		GroupID:               filters.GroupID,
		Model:                 filters.Model,
		BillingMode:           filters.BillingMode,
		RequestType:           filters.RequestType,
		Stream:                filters.Stream,
		NativeCompactionV2:    filters.NativeCompactionV2,
		BillingType:           filters.BillingType,
		UpstreamModelMismatch: filters.UpstreamModelMismatch,
	})
}

// getStatsCached 命中则返回缓存,未命中则回源 usageService 并写缓存。
func (h *UsageHandler) getStatsCached(ctx context.Context, filters usagestats.UsageLogFilters) (*usagestats.UsageStats, bool, error) {
	key := usageStatsCacheKey(filters)
	entry, hit, err := usageStatsCache.loadReport(ctx, key, false, func(loadCtx context.Context) (any, error) {
		return h.usageService.GetStatsWithFilters(loadCtx, filters)
	})
	if err != nil {
		return nil, hit, err
	}
	stats, err := snapshotPayloadAs[*usagestats.UsageStats](entry.Payload)
	return stats, hit, err
}

func (h *UsageHandler) getStatsFresh(ctx context.Context, filters usagestats.UsageLogFilters) (*usagestats.UsageStats, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	result := h.statsBypass.DoChan(usageStatsCacheKey(filters), func() (value any, err error) {
		defer usagestats.RecoverReportLoad(&err)
		loadCtx, cancel := dashboardReportLoadContext(ctx, true)
		defer cancel()
		return h.usageService.GetStatsWithFilters(loadCtx, filters)
	})
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case reply := <-result:
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if reply.Err != nil {
			return nil, reply.Err
		}
		return reply.Val.(*usagestats.UsageStats), nil
	}
}

func writeUsageStatsError(c *gin.Context, err error) {
	code, status := infraerrors.ToHTTP(err)
	if code < http.StatusInternalServerError {
		response.ErrorFrom(c, err)
		return
	}
	if code == http.StatusServiceUnavailable {
		if seconds, err := strconv.Atoi(status.Metadata["retry_after"]); err == nil && seconds > 0 {
			c.Header("Retry-After", strconv.Itoa(seconds))
		}
	}
	logReportLoadFailure(c.Request.Context(), "usage-stats", parseBoolQueryWithDefault(c.Query("nocache"), false), reportLoadPhaseResponse, 0, 0, 0, 0, 0, err)
	response.ErrorWithDetails(c, code, status.Message, status.Reason, status.Metadata)
}
