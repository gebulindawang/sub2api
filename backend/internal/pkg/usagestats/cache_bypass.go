package usagestats

import (
	"context"
	"sync/atomic"
)

type usageStatsCacheBypassKey struct{}
type usageStatsLoadContextKey struct{}
type usageStatsSchedulerKey struct{}
type usageStatsSourceKey struct{}

type UsageStatsLoadScheduler func(context.Context, string) (context.Context, func(), error)

var usageStatsLoadContextIDs atomic.Uint64

// WithUsageStatsCacheBypass marks ctx so repository-level usage stats caches
// skip stale entries and reload fresh data while still coalescing concurrent
// refreshes via singleflight and writing the refreshed value back to cache.
func WithUsageStatsCacheBypass(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, usageStatsCacheBypassKey{}, true)
}

// ShouldBypassUsageStatsCache reports whether ctx requested a repository-level
// usage stats cache bypass.
func ShouldBypassUsageStatsCache(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	bypass, ok := ctx.Value(usageStatsCacheBypassKey{}).(bool)
	return ok && bypass
}

func WithUsageStatsLoadContext(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if UsageStatsLoadContextID(ctx) != 0 {
		return ctx
	}
	id := usageStatsLoadContextIDs.Add(1)
	return context.WithValue(ctx, usageStatsLoadContextKey{}, id)
}

func ShouldUseUsageStatsLoadContext(ctx context.Context) bool {
	return UsageStatsLoadContextID(ctx) != 0
}

func UsageStatsLoadContextID(ctx context.Context) uint64 {
	if ctx == nil {
		return 0
	}
	id, _ := ctx.Value(usageStatsLoadContextKey{}).(uint64)
	return id
}

func WithUsageStatsLoadScheduler(ctx context.Context, scheduler UsageStatsLoadScheduler) context.Context {
	return context.WithValue(WithUsageStatsLoadContext(ctx), usageStatsSchedulerKey{}, scheduler)
}

func AcquireUsageStatsSource(ctx context.Context, name string) (context.Context, func(), error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ctx, nil, err
	}
	if active, _ := ctx.Value(usageStatsSourceKey{}).(bool); active {
		return ctx, func() {}, nil
	}
	scheduler, _ := ctx.Value(usageStatsSchedulerKey{}).(UsageStatsLoadScheduler)
	if scheduler == nil {
		return ctx, func() {}, nil
	}
	workCtx, release, err := scheduler(ctx, name)
	if err != nil {
		return ctx, nil, err
	}
	return context.WithValue(workCtx, usageStatsSourceKey{}, true), release, nil
}
