package repository

import (
	"context"
	"fmt"
	"strings"

	"github.com/lib/pq"
)

const (
	rollupInboundKey  = `COALESCE(NULLIF(TRIM(inbound_endpoint), ''), 'unknown')`
	rollupUpstreamKey = `COALESCE(NULLIF(TRIM(upstream_endpoint), ''), 'unknown')`
	rollupPathKey     = rollupInboundKey + ` || ' -> ' || ` + rollupUpstreamKey
	rollupCostCast    = "::numeric(20, 10)"

	// Match dashboardDimensionDirectMeasuresSQL in order and storage precision.
	// In particular, NULL durations count as requests but not as timed requests.
	rollupRawMeasuresSQL = `COUNT(*) AS total_requests,
		COALESCE(SUM(input_tokens), 0)::bigint AS input_tokens,
		COALESCE(SUM(output_tokens), 0)::bigint AS output_tokens,
		COALESCE(SUM(cache_creation_tokens), 0)::bigint AS cache_creation_tokens,
		COALESCE(SUM(cache_read_tokens), 0)::bigint AS cache_read_tokens,
		COALESCE(SUM(total_cost), 0)` + rollupCostCast + ` AS total_cost,
		COALESCE(SUM(actual_cost), 0)` + rollupCostCast + ` AS actual_cost,
		COALESCE(SUM(COALESCE(account_stats_cost, total_cost) * COALESCE(account_rate_multiplier, 1)), 0)` + rollupCostCast + ` AS account_cost,
		COUNT(duration_ms) AS duration_count,
		COALESCE(SUM(duration_ms), 0)::bigint AS total_duration_ms`
)

// Generate hours independently. A missing base row can be an empty hour or
// data loss. With no explicit zero row, let raw distinguish the two.
const dashboardKeysCoverageSQL = `NOT EXISTS (
		SELECT 1 FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 microsecond', interval '1 hour') hours(bucket_start)
		LEFT JOIN usage_dashboard_hourly_dimension_coverage c USING (bucket_start)
		LEFT JOIN usage_dashboard_hourly h USING (bucket_start)
		WHERE c.computed_at IS NULL OR h.bucket_start IS NULL
	) AND`

func rawDimensionKey(kind string) string {
	switch kind {
	case "user":
		return "user_id::text"
	case "model", "user_model":
		return dashboardDimensionRequestedModelExpr
	case "model_upstream", "user_model_upstream":
		return dashboardDimensionUpstreamModelExpr
	case "model_mapping", "user_model_mapping":
		return dashboardDimensionRequestedModelExpr + ` || ' -> ' || ` + dashboardDimensionUpstreamModelExpr
	case "group", "user_group":
		return "COALESCE(group_id, 0)::text"
	case "summary":
		return "''::text"
	case "inbound_endpoint":
		return rollupInboundKey
	case "upstream_endpoint":
		return rollupUpstreamKey
	case "endpoint_path":
		return rollupPathKey
	default:
		return ""
	}
}

// Compare every (hour, user, group, family, key) and its additive measures in
// one snapshot. EXCEPT ALL rejects missing, extra and duplicate projections,
// even when totals agree. Group readers separately fetch uncovered hours.
func (r *usageLogRepository) rollupKeysMatch(ctx context.Context, w rollupWindow, rawUser, rawGroup, rawKeys, rawFilter, actual, coverage string, args []any) bool {
	if hasSubHourOffsetShift(w.from, w.cutoff) || isRepeatedLocalHour(w.from) || isRepeatedLocalHour(w.cutoff) {
		return false
	}
	const hour = `date_bin(interval '1 hour', created_at, $1::timestamptz)`
	if exclude, arg, ok := w.hourlyExclusionFilter(hour, len(args)+1); ok {
		rawFilter += exclude
		exclude, _, _ = w.hourlyExclusionFilter("bucket_start", len(args)+1)
		actual += exclude
		args = append(args, arg)
	}
	expected := `SELECT ` + hour + ` AS bucket_start, ` + rawUser + `, ` + rawGroup + ` AS group_id, k.kind, k.key, ` + rollupRawMeasuresSQL + `
			FROM usage_logs
			CROSS JOIN LATERAL (VALUES ` + rawKeys + `) AS k(kind, key)
			WHERE created_at >= $1 AND created_at < $2` + rawFilter + `
			GROUP BY 1, 2, 3, 4, 5`
	query := `SELECT (` + coverage + ` NOT EXISTS (
		WITH expected AS (` + expected + `), actual AS (` + actual + `)
		(SELECT * FROM expected EXCEPT ALL SELECT * FROM actual)
		UNION ALL
		(SELECT * FROM actual EXCEPT ALL SELECT * FROM expected)
	))`
	var complete bool
	return scanSingleRow(ctx, r.sql, query, args, &complete) == nil && complete
}

func (r *usageLogRepository) dashboardKeysMatch(ctx context.Context, w rollupWindow, dimensionType string, userID int64) bool {
	if userID == 0 && (dimensionType == "user" || dimensionType == "endpoint" || dimensionType == "model") {
		return r.dashboardGlobalKeysMatchByHour(ctx, w, dimensionType)
	}
	args := []any{w.from, w.cutoff, dimensionType}
	filter := ""
	if userID > 0 {
		filter = " AND user_id = $4"
		args = append(args, userID)
	}
	rawUser, rawGroup := "0::bigint", "0::bigint"
	if dimensionType == "user" || strings.HasPrefix(dimensionType, "user_") {
		rawUser = "user_id"
	}
	actual := `SELECT bucket_start, user_id, group_id, endpoint_type, dimension_key, ` + dashboardDimensionDirectMeasuresSQL + `
		FROM usage_dashboard_hourly_dimensions
		WHERE bucket_start >= $1 AND bucket_start < $2 AND dimension_type = $3` + filter
	var keys string
	switch dimensionType {
	case "user_endpoint":
		// Full stats read both endpoint detail and a separate totals projection.
		// A NULL kind distinguishes totals from every stored endpoint_type.
		keys = `('inbound', ` + rollupInboundKey + `), ('upstream', ` + rollupUpstreamKey + `),
			('path', ` + rollupPathKey + `)`
		keys += `, (NULL::text, user_id::text)`
		actual += ` UNION ALL SELECT bucket_start, user_id, group_id, NULL::text, dimension_key, ` + dashboardDimensionDirectMeasuresSQL + `
				FROM usage_dashboard_hourly_dimensions
				WHERE dimension_type = 'user' AND bucket_start >= $1 AND bucket_start < $2` + filter
	case "group", "user_group":
		rawGroup = "COALESCE(group_id, 0)"
		keys = `('', ` + rawDimensionKey(dimensionType) + `)`
	case "user", "model", "model_upstream", "model_mapping", "user_model", "user_model_upstream", "user_model_mapping":
		keys = `('', ` + rawDimensionKey(dimensionType) + `)`
	default:
		return false
	}
	return r.rollupKeysMatch(ctx, w, rawUser, rawGroup, keys, filter, actual, dashboardKeysCoverageSQL, args)
}

// Each proof compares the complete multiset for one closed hour. Work for
// healthy history stays bounded by an hour's groups. Starting with the newest
// hour allows a mismatch there to skip scans of older hours before raw fallback.
func (r *usageLogRepository) dashboardGlobalKeysMatchByHour(ctx context.Context, w rollupWindow, dimensionType string) bool {
	if hasSubHourOffsetShift(w.from, w.cutoff) || isRepeatedLocalHour(w.from) || isRepeatedLocalHour(w.cutoff) {
		return false
	}
	const raw = `FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
		AND created_at >= hours.start AND created_at < hours.start + interval '1 hour'`
	const withinHour = `bucket_start >= hours.start AND bucket_start < hours.start + interval '1 hour'`
	expected := `SELECT hours.start, user_id, 0::bigint, ''::text, user_id::text, ` + rollupRawMeasuresSQL + `
		` + raw + ` GROUP BY user_id`
	actual := `SELECT bucket_start, user_id, group_id, endpoint_type, dimension_key, ` + dashboardDimensionDirectMeasuresSQL + `
		FROM usage_dashboard_hourly_dimensions WHERE dimension_type = $3 AND ` + withinHour
	switch dimensionType {
	case "model":
		expected = `SELECT hours.start, 0::bigint, 0::bigint, ''::text, ` + dashboardDimensionRequestedModelExpr + `, ` + rollupRawMeasuresSQL + `
			` + raw + ` GROUP BY 5`
	case "endpoint":
		expected = dashboardEndpointExpectedSQL(raw)
		// An explicit all-zero base row represents a genuinely empty hour.
		// Include off-grid and non-zero rows in the multiset comparison.
		actual += ` UNION ALL SELECT bucket_start, 0, 0, NULL::text, '', ` + dashboardDimensionDirectMeasuresSQL + `
			FROM usage_dashboard_hourly WHERE ` + withinHour + `
			AND ROW(` + dashboardDimensionDirectMeasuresSQL + `) IS DISTINCT FROM ROW(0,0,0,0,0,0,0,0,0,0)`
	}
	query := `SELECT (` + dashboardKeysCoverageSQL + ` NOT EXISTS (
		SELECT 1 FROM generate_series($2::timestamptz - interval '1 hour', $1::timestamptz, interval '-1 hour') hours(start)
		WHERE EXISTS (
			WITH expected AS (` + expected + `), actual AS (` + actual + `)
			(SELECT * FROM expected EXCEPT ALL SELECT * FROM actual)
			UNION ALL
			(SELECT * FROM actual EXCEPT ALL SELECT * FROM expected)
		)
	))`
	var complete bool
	return scanSingleRow(ctx, r.sql, query, []any{w.from, w.cutoff, dimensionType}, &complete) == nil && complete
}

func dashboardEndpointExpectedSQL(raw string) string {
	// Group source rows once into per-user and endpoint-pair totals. Expand
	// only the compact endpoint pairs into the three endpoint projections.
	// Base totals round each user's costs first. Endpoint totals round after
	// the final grouping, including pairs with the same concatenated key.
	measures := strings.ReplaceAll(rollupRawMeasuresSQL, rollupCostCast, "")
	baseMeasures := dashboardDimensionRollupMeasuresSQL
	endpointMeasures := dashboardDimensionRollupMeasuresSQL
	for _, name := range []string{"total_cost", "actual_cost", "account_cost"} {
		sum := "SUM(" + name + ")"
		baseMeasures = strings.ReplaceAll(baseMeasures, sum, "SUM("+name+rollupCostCast+")")
		endpointMeasures = strings.ReplaceAll(endpointMeasures, sum, sum+rollupCostCast)
	}
	return `WITH raw_groups AS MATERIALIZED (
		SELECT GROUPING(user_id) AS endpoint_pair,
			` + rollupInboundKey + ` AS inbound, ` + rollupUpstreamKey + ` AS upstream,
			` + measures + `
		` + raw + `
		GROUP BY GROUPING SETS ((user_id), (inbound, upstream))
	)
	SELECT hours.start, 0::bigint, 0::bigint, NULL::text, ''::text, ` + baseMeasures + `
	FROM raw_groups WHERE endpoint_pair = 0 HAVING COUNT(*) > 0
	UNION ALL
	SELECT hours.start, 0::bigint, 0::bigint, k.kind, k.key, ` + endpointMeasures + `
	FROM raw_groups
	CROSS JOIN LATERAL (VALUES ('inbound', inbound), ('upstream', upstream), ('path', inbound || ' -> ' || upstream)) k(kind, key)
	WHERE endpoint_pair = 1 GROUP BY k.kind, k.key`
}

// baseHourlyMetricsMatch independently rebuilds the base hourly writer's
// per-user aggregates before comparing the summed ten-column projection with
// usage_dashboard_hourly. A covered hour without a physical row falls back
// to raw, which also preserves the sparse result for genuinely empty hours.
func (r *usageLogRepository) baseHourlyMetricsMatch(ctx context.Context, w rollupWindow) bool {
	if hasSubHourOffsetShift(w.from, w.cutoff) || isRepeatedLocalHour(w.from) || isRepeatedLocalHour(w.cutoff) {
		return false
	}
	const hour = `date_bin(interval '1 hour', created_at, $1::timestamptz)`
	perUser := `SELECT ` + hour + ` AS bucket_start, user_id, ` + rollupRawMeasuresSQL + `
		FROM usage_logs
		WHERE created_at >= $1 AND created_at < $2
		GROUP BY 1, 2`
	expected := `SELECT bucket_start, ` + dashboardDimensionRollupMeasuresSQL + `
		FROM (` + perUser + `) AS per_user
		GROUP BY 1`
	actual := `SELECT bucket_start, ` + dashboardDimensionDirectMeasuresSQL + `
		FROM usage_dashboard_hourly
		WHERE bucket_start >= $1 AND bucket_start < $2`
	// The physical MIN(bucket_start) can move after a delete. Reject a
	// shortened window when any skipped closed hour still has coverage.
	coverage := `NOT EXISTS (
		SELECT 1
		FROM usage_dashboard_hourly_dimension_coverage
		WHERE bucket_start >= $3 AND bucket_start < $1 AND computed_at IS NOT NULL
		UNION ALL
		SELECT 1
		FROM generate_series($1::timestamptz, $2::timestamptz - interval '1 microsecond', interval '1 hour') hours(bucket_start)
		LEFT JOIN usage_dashboard_hourly_dimension_coverage c USING (bucket_start)
		LEFT JOIN usage_dashboard_hourly h USING (bucket_start)
		WHERE c.computed_at IS NULL OR h.bucket_start IS NULL
	)`
	query := `SELECT (` + coverage + ` AND NOT EXISTS (
		WITH expected AS (` + expected + `), actual AS (` + actual + `)
		(SELECT * FROM expected EXCEPT ALL SELECT * FROM actual)
		UNION ALL
		(SELECT * FROM actual EXCEPT ALL SELECT * FROM expected)
	))`
	var complete bool
	args := []any{w.from, w.cutoff, ceilLocalHour(w.start)}
	return scanSingleRow(ctx, r.sql, query, args, &complete) == nil && complete
}

func (r *usageLogRepository) groupKeysMatch(ctx context.Context, w rollupWindow, groupID int64, kinds ...string) bool {
	keys := make([]string, 0, len(kinds))
	for i, kind := range kinds {
		expr := rawDimensionKey(kind)
		if expr == "" {
			return false
		}
		keys = append(keys, fmt.Sprintf("(($4::text[])[%d], %s)", i+1, expr))
	}
	const actual = `SELECT bucket_start, 0::bigint, group_id, dimension_type,
		dimension_key, ` + dashboardDimensionDirectMeasuresSQL + `
		FROM usage_group_hourly_dimensions
		WHERE bucket_start >= $1 AND bucket_start < $2 AND group_id = $3 AND dimension_type = ANY($4::text[])`
	args := []any{w.from, w.cutoff, groupID, pq.Array(kinds)}
	return r.rollupKeysMatch(ctx, w, "0::bigint", "group_id", strings.Join(keys, ", "), " AND group_id = $3", actual, "", args)
}
