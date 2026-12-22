package usagestats

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestUsageStatsCacheBypassContext(t *testing.T) {
	var nilCtx context.Context
	require.False(t, ShouldBypassUsageStatsCache(nilCtx))
	require.False(t, ShouldBypassUsageStatsCache(context.Background()))

	bypassCtx := WithUsageStatsCacheBypass(context.Background())
	require.True(t, ShouldBypassUsageStatsCache(bypassCtx))
	require.True(t, ShouldBypassUsageStatsCache(context.WithoutCancel(bypassCtx)))
	require.True(t, ShouldBypassUsageStatsCache(WithUsageStatsCacheBypass(nilCtx)))
}

func TestUsageStatsLoadContextMarkerSurvivesDerivedContexts(t *testing.T) {
	ctx := WithUsageStatsLoadContext(context.Background())
	require.True(t, ShouldUseUsageStatsLoadContext(ctx))
	require.NotZero(t, UsageStatsLoadContextID(ctx))
	require.Equal(t, ctx, WithUsageStatsLoadContext(ctx))

	child, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	require.True(t, ShouldUseUsageStatsLoadContext(child))
	require.Equal(t, UsageStatsLoadContextID(ctx), UsageStatsLoadContextID(child))
	require.False(t, ShouldUseUsageStatsLoadContext(context.Background()))
}
