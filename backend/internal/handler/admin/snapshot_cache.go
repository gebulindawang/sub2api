package admin

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
	"golang.org/x/sync/singleflight"
)

const (
	// reportCacheTTL keeps the expensive admin reports warm across normal panel
	// refreshes. The underlying data is still refreshed on the next cache miss.
	reportCacheTTL = 5 * time.Minute
	// Keep cold report loads bounded so a slow query cannot pin connections or
	// starve other admin panels.
	reportCacheLoadTimeout     = 15 * time.Second
	reportCacheSQLQueueTimeout = 45 * time.Second
	reportCacheTotalTimeout    = reportCacheSQLQueueTimeout + reportCacheLoadTimeout
	reportCacheMaxPending      = 12
	reportCacheMaxEntries      = 256
	reportCacheMaxLoads        = 2
	reportCacheFamilyMaxLoads  = 3
	reportCacheSweepEvery      = 30 * time.Second
	reportCacheMaxPayload      = 4 << 20
	reportCacheRefreshCooldown = 2 * time.Second
)

// reportCacheLoadSlots is the default shared budget; named report families each
// get their own slot pool via reportCacheSlotsForFamily so one slow report
// family cannot block unrelated admin pages.
var reportCacheLoadSlots = make(chan struct{}, reportCacheMaxLoads)

var reportCacheGlobalLoadSlots = make(chan struct{}, reportCacheMaxLoads)
var reportCachePendingLoads = make(chan struct{}, reportCacheMaxPending)
var errReportQueueFull = errors.New("admin report queue is full")
var reportCacheFamilySlots sync.Map // map[string]chan struct{}
var reportCacheRedis atomic.Pointer[redis.Client]
var snapshotCacheReleaseLockScript = redis.NewScript(`if redis.call('get', KEYS[1]) == ARGV[1] then return redis.call('del', KEYS[1]) else return 0 end`)

type reportQueueDeadlineKey struct{}

const dashboardStatsRevisionRedisKey = "sub2api:admin:report:v1:dashboard-stats-rev"

var (
	dashboardStatsLocalRev    atomic.Uint64
	dashboardStatsInvalidator atomic.Pointer[func(context.Context)]
)

// ConfigureDashboardStatsInvalidator registers the callback used by admin
// entity-mutation handlers (accounts/users) to evict DashboardService's
// overview stats cache immediately after writes.
func ConfigureDashboardStatsInvalidator(fn func(context.Context)) {
	if fn == nil {
		dashboardStatsInvalidator.Store(nil)
		return
	}
	f := fn
	dashboardStatsInvalidator.Store(&f)
}

func dashboardStatsCacheRevision() string {
	local := dashboardStatsLocalRev.Load()
	if client := reportCacheRedis.Load(); client != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 250*time.Millisecond)
		defer cancel()
		if val, err := client.Get(ctx, dashboardStatsRevisionRedisKey).Result(); err == nil && val != "" {
			return val
		}
	}
	if local == 0 {
		return ""
	}
	return strconv.FormatUint(local, 10)
}

func invalidateDashboardStatsCaches(ctx context.Context) {
	dashboardStatsLocalRev.Add(1)
	dashboardSnapshotV2Cache.Clear()
	if client := reportCacheRedis.Load(); client != nil {
		rctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
		defer cancel()
		_ = client.Incr(rctx, dashboardStatsRevisionRedisKey).Err()
	}
	if fn := dashboardStatsInvalidator.Load(); fn != nil && *fn != nil {
		(*fn)(ctx)
	}
}

func reportCacheSlotsForFamily(namespace string) chan struct{} {
	family := strings.TrimSpace(namespace)
	if family == "" || family == "default" {
		return reportCacheLoadSlots
	}
	if existing, ok := reportCacheFamilySlots.Load(family); ok {
		if ch, valid := existing.(chan struct{}); valid {
			return ch
		}
	}
	ch := make(chan struct{}, reportCacheFamilyMaxLoads)
	actual, _ := reportCacheFamilySlots.LoadOrStore(family, ch)
	if loaded, valid := actual.(chan struct{}); valid {
		return loaded
	}
	return ch
}

func acquireReportLoadSlots(ctx context.Context) (func(), time.Duration, error) {
	startedAt := time.Now()
	queueCtx, cancel := reportQueueContext(ctx)
	defer cancel()
	globalSlots, pending := reportCacheGlobalLoadSlots, reportCachePendingLoads
	select {
	case pending <- struct{}{}:
	default:
		return nil, time.Since(startedAt), errReportQueueFull
	}
	select {
	case globalSlots <- struct{}{}:
	case <-queueCtx.Done():
		<-pending
		return nil, time.Since(startedAt), queueCtx.Err()
	}
	var releaseOnce sync.Once
	release := func() {
		releaseOnce.Do(func() {
			<-globalSlots
			<-pending
		})
	}
	if err := queueCtx.Err(); err != nil {
		release()
		return nil, time.Since(startedAt), err
	}
	return release, time.Since(startedAt), nil
}

func reportQueueContext(ctx context.Context) (context.Context, context.CancelFunc) {
	if deadline, ok := ctx.Value(reportQueueDeadlineKey{}).(time.Time); ok {
		return context.WithDeadline(ctx, deadline)
	}
	return context.WithTimeout(ctx, reportCacheSQLQueueTimeout)
}

// ConfigureReportCacheRedis installs the shared cache used by all API
// replicas. A nil client disables the distributed layer and keeps the local
// cache fallback fully functional.
func ConfigureReportCacheRedis(client *redis.Client) {
	reportCacheRedis.Store(client)
}

// reportCacheLoadContext lets an in-flight report finish after a browser aborts
// so a retry can reuse the result instead of cancelling the expensive SQL scan.
func reportCacheLoadContext(parent context.Context) (context.Context, context.CancelFunc) {
	base := context.Background()
	if parent != nil {
		base = context.WithoutCancel(parent)
	}
	return context.WithTimeout(base, reportCacheLoadTimeout)
}

func dashboardReportLoadContext(parent context.Context, forceRefresh bool) (context.Context, context.CancelFunc) {
	base := context.Background()
	if parent != nil {
		base = context.WithoutCancel(parent)
	}
	loadCtx, cancel := context.WithTimeout(base, reportCacheTotalTimeout)
	loadCtx = context.WithValue(loadCtx, reportQueueDeadlineKey{}, time.Now().Add(reportCacheSQLQueueTimeout))
	loadCtx = usagestats.WithUsageStatsLoadScheduler(loadCtx, acquireDashboardReportSource)
	if forceRefresh {
		loadCtx = usagestats.WithUsageStatsCacheBypass(loadCtx)
	}
	return loadCtx, cancel
}

// reportCacheVersion identifies the cache key schema version so each cache's
// configured TTL (e.g. 2-5m) actually holds instead of forcing a synchronized
// 1-minute stampede across all admin report keys.
func reportCacheVersion() string {
	return "v1"
}

type snapshotCacheEntry struct {
	ETag      string
	Payload   any
	ExpiresAt time.Time
}

type snapshotRefreshGenEntry struct {
	gen uint64
	at  time.Time
}

type snapshotCache struct {
	mu              sync.RWMutex
	ttl             time.Duration
	items           map[string]snapshotCacheEntry
	lastRefreshAt   map[string]time.Time
	refreshGen      map[string]snapshotRefreshGenEntry
	nextRefreshGen  atomic.Uint64
	clearGen        uint64
	refreshCooldown time.Duration
	sf              singleflight.Group
	sweepEvery      time.Duration
	lastSweepAt     time.Time
	namespace       string
	loadSlots       chan struct{}
}

type snapshotCacheLoadResult struct {
	Entry snapshotCacheEntry
	Hit   bool
}

func newSnapshotCache(ttl time.Duration) *snapshotCache {
	return newNamedSnapshotCache("default", ttl)
}

func newNamedSnapshotCache(namespace string, ttl time.Duration) *snapshotCache {
	return newNamedSnapshotCacheWithLoadSlots(namespace, ttl, reportCacheSlotsForFamily(namespace))
}

func newNamedSnapshotCacheWithLoadSlots(namespace string, ttl time.Duration, loadSlots chan struct{}) *snapshotCache {
	if ttl <= 0 {
		ttl = 30 * time.Second
	}
	if strings.TrimSpace(namespace) == "" {
		namespace = "default"
	}
	return &snapshotCache{
		ttl:             ttl,
		items:           make(map[string]snapshotCacheEntry),
		lastRefreshAt:   make(map[string]time.Time),
		refreshGen:      make(map[string]snapshotRefreshGenEntry),
		refreshCooldown: reportCacheRefreshCooldown,
		sweepEvery:      reportCacheSweepEvery,
		lastSweepAt:     time.Now(),
		namespace:       namespace,
		loadSlots:       loadSlots,
	}
}

func (c *snapshotCache) managesUsageStats() bool {
	return c.namespace == "usage-stats" || strings.HasPrefix(c.namespace, "dashboard-") && !strings.HasPrefix(c.namespace, "dashboard-batch-")
}

func (c *snapshotCache) redisKey(key string) string {
	sum := sha256.Sum256([]byte(key))
	return fmt.Sprintf("sub2api:admin:report:v1:%s:%x", c.namespace, sum[:])
}

func (c *snapshotCache) sharedGet(parent context.Context, key string) (snapshotCacheEntry, bool) {
	client := reportCacheRedis.Load()
	if client == nil || key == "" {
		return snapshotCacheEntry{}, false
	}
	ctx, cancel := context.WithTimeout(parent, 750*time.Millisecond)
	defer cancel()
	raw, err := client.Get(ctx, c.redisKey(key)).Bytes()
	if err != nil || len(raw) == 0 {
		return snapshotCacheEntry{}, false
	}
	if len(raw) > reportCacheMaxPayload {
		return snapshotCacheEntry{}, false
	}
	return snapshotCacheEntry{
		ETag:      buildETagFromAny(json.RawMessage(raw)),
		Payload:   json.RawMessage(raw),
		ExpiresAt: time.Now().Add(c.ttl),
	}, true
}

func (c *snapshotCache) sharedSet(parent context.Context, key string, payload any) {
	client := reportCacheRedis.Load()
	if client == nil || key == "" {
		return
	}
	raw, err := json.Marshal(payload)
	if err != nil || len(raw) == 0 || len(raw) > reportCacheMaxPayload {
		return
	}
	ctx, cancel := context.WithTimeout(parent, 750*time.Millisecond)
	defer cancel()
	_ = client.Set(ctx, c.redisKey(key), raw, c.ttl).Err()
}

func (c *snapshotCache) sharedLock(ctx context.Context, key string) (string, string, bool) {
	client := reportCacheRedis.Load()
	if client == nil || key == "" {
		return "", "", true
	}
	token := fmt.Sprintf("%d", time.Now().UnixNano())
	lockKey := c.redisKey(key) + ":lock"
	ttl := reportCacheLoadTimeout + 5*time.Second
	if c.managesUsageStats() {
		ttl = reportCacheTotalTimeout + 15*time.Second
	}
	lockCtx, cancel := context.WithTimeout(ctx, 750*time.Millisecond)
	defer cancel()
	ok, err := client.SetNX(lockCtx, lockKey, token, ttl).Result()
	if err != nil {
		// Redis is an optimization. Continue locally if it is unavailable.
		return "", "", true
	}
	if ok {
		return lockKey, token, true
	}
	return lockKey, "", false
}

func (c *snapshotCache) sharedUnlock(lockKey, token string) {
	client := reportCacheRedis.Load()
	if client == nil || lockKey == "" || token == "" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 750*time.Millisecond)
	defer cancel()
	_, _ = snapshotCacheReleaseLockScript.Run(ctx, client, []string{lockKey}, token).Result()
}

func (c *snapshotCache) acquireReportLock(ctx context.Context, key string) (string, string, snapshotCacheEntry, bool, error) {
	for {
		if err := ctx.Err(); err != nil {
			return "", "", snapshotCacheEntry{}, false, err
		}
		lockKey, token, acquired := c.sharedLock(ctx, key)
		if entry, ok := c.sharedGet(ctx, key); ok {
			c.sharedUnlock(lockKey, token)
			return "", "", entry, true, nil
		}
		if acquired {
			return lockKey, token, snapshotCacheEntry{}, false, nil
		}
		select {
		case <-ctx.Done():
			return "", "", snapshotCacheEntry{}, false, ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// sweepLocked removes expired entries at a bounded cadence. It is performed
// on cache access rather than in a goroutine so each cache has no shutdown
// lifecycle and tests do not leak background workers.
func (c *snapshotCache) sweepLocked(now time.Time) {
	if c == nil || c.sweepEvery <= 0 || now.Sub(c.lastSweepAt) < c.sweepEvery {
		return
	}
	for key, entry := range c.items {
		if !now.Before(entry.ExpiresAt) {
			delete(c.items, key)
		}
	}
	if c.refreshCooldown > 0 {
		for key, refreshedAt := range c.lastRefreshAt {
			if now.Sub(refreshedAt) >= c.refreshCooldown {
				delete(c.lastRefreshAt, key)
			}
		}
	}
	for key, genEntry := range c.refreshGen {
		if now.Sub(genEntry.at) >= 2*time.Minute {
			delete(c.refreshGen, key)
		}
	}
	c.lastSweepAt = now
}

func (c *snapshotCache) Get(key string) (snapshotCacheEntry, bool) {
	if c == nil || key == "" {
		return snapshotCacheEntry{}, false
	}
	now := time.Now()

	c.mu.Lock()
	c.sweepLocked(now)
	entry, ok := c.items[key]
	c.mu.Unlock()
	if !ok {
		return snapshotCacheEntry{}, false
	}
	if now.After(entry.ExpiresAt) {
		c.mu.Lock()
		// Avoid deleting a newer value inserted after the initial read.
		if current, exists := c.items[key]; exists &&
			current.ExpiresAt.Equal(entry.ExpiresAt) && current.ETag == entry.ETag {
			delete(c.items, key)
		}
		c.mu.Unlock()
		return snapshotCacheEntry{}, false
	}
	return entry, true
}

func (c *snapshotCache) setLocked(key string, entry snapshotCacheEntry) {
	now := time.Now()
	c.sweepLocked(now)
	if len(c.items) >= reportCacheMaxEntries {
		for existingKey, existing := range c.items {
			if now.After(existing.ExpiresAt) {
				delete(c.items, existingKey)
			}
		}
		// Keep the cache bounded even when every key is still fresh. The oldest
		// entry is a conservative eviction choice and avoids unbounded RSS growth
		// from arbitrary date/filter combinations.
		if len(c.items) >= reportCacheMaxEntries {
			oldestKey := ""
			var oldest time.Time
			for existingKey, existing := range c.items {
				if oldestKey == "" || existing.ExpiresAt.Before(oldest) {
					oldestKey = existingKey
					oldest = existing.ExpiresAt
				}
			}
			if oldestKey != "" {
				delete(c.items, oldestKey)
			}
		}
	}
	c.items[key] = entry
}

func (c *snapshotCache) Set(key string, payload any) snapshotCacheEntry {
	if c == nil {
		return snapshotCacheEntry{}
	}
	entry := snapshotCacheEntry{
		ETag:      buildETagFromAny(payload),
		Payload:   payload,
		ExpiresAt: time.Now().Add(c.ttl),
	}
	if key == "" {
		return entry
	}
	c.mu.Lock()
	c.setLocked(key, entry)
	c.mu.Unlock()
	return entry
}

// Clear drops all in-memory snapshot entries and advances generation counters
// so concurrent pre-invalidation loads cannot write stale data back into L1.
func (c *snapshotCache) Clear() {
	if c == nil {
		return
	}
	gen := c.nextRefreshGen.Add(1)
	now := time.Now()
	c.mu.Lock()
	c.clearGen = gen
	for key := range c.items {
		if c.refreshGen == nil {
			c.refreshGen = make(map[string]snapshotRefreshGenEntry)
		}
		c.refreshGen[key] = snapshotRefreshGenEntry{gen: gen, at: now}
	}
	clear(c.items)
	clear(c.lastRefreshAt)
	c.mu.Unlock()
}

func (c *snapshotCache) currentRefreshGen(key string) uint64 {
	if c == nil || key == "" {
		return 0
	}
	c.mu.RLock()
	gen := max(c.clearGen, c.refreshGen[key].gen)
	c.mu.RUnlock()
	return gen
}

func (c *snapshotCache) bumpRefreshGen(key string) uint64 {
	if c == nil || key == "" {
		return 0
	}
	gen := c.nextRefreshGen.Add(1)
	now := time.Now()
	c.mu.Lock()
	if c.refreshGen == nil {
		c.refreshGen = make(map[string]snapshotRefreshGenEntry)
	}
	c.refreshGen[key] = snapshotRefreshGenEntry{gen: gen, at: now}
	c.mu.Unlock()
	return gen
}

func (c *snapshotCache) setIfGenerationCurrent(key string, expectedGen uint64, payload any) (snapshotCacheEntry, bool) {
	if c == nil {
		return snapshotCacheEntry{}, false
	}
	entry := snapshotCacheEntry{
		ETag:      buildETagFromAny(payload),
		Payload:   payload,
		ExpiresAt: time.Now().Add(c.ttl),
	}
	if key == "" {
		return entry, true
	}
	c.mu.Lock()
	if max(c.clearGen, c.refreshGen[key].gen) != expectedGen {
		current, exists := c.items[key]
		c.mu.Unlock()
		if exists && !time.Now().After(current.ExpiresAt) {
			return current, false
		}
		return entry, false
	}
	c.setLocked(key, entry)
	c.mu.Unlock()
	return entry, true
}

func (c *snapshotCache) GetOrLoad(key string, load func() (any, error)) (snapshotCacheEntry, bool, error) {
	return c.GetOrLoadContext(context.Background(), key, load)
}

func (c *snapshotCache) recentlyRefreshed(key string) (snapshotCacheEntry, bool) {
	if c == nil || key == "" || c.refreshCooldown <= 0 {
		return snapshotCacheEntry{}, false
	}
	now := time.Now()
	c.mu.RLock()
	refreshedAt, ok := c.lastRefreshAt[key]
	entry, hasEntry := c.items[key]
	c.mu.RUnlock()
	if !ok || !hasEntry || now.Sub(refreshedAt) >= c.refreshCooldown || now.After(entry.ExpiresAt) {
		return snapshotCacheEntry{}, false
	}
	return entry, true
}

func (c *snapshotCache) markRefreshed(key string) {
	if c == nil || key == "" || c.refreshCooldown <= 0 {
		return
	}
	now := time.Now()
	c.mu.Lock()
	if c.lastRefreshAt == nil {
		c.lastRefreshAt = make(map[string]time.Time)
	}
	c.lastRefreshAt[key] = now
	c.mu.Unlock()
}

func (c *snapshotCache) GetOrLoadContextWithRefresh(ctx context.Context, key string, forceRefresh bool, load func() (any, error)) (snapshotCacheEntry, bool, error) {
	if load == nil {
		return snapshotCacheEntry{}, false, nil
	}
	return c.loadReport(ctx, key, forceRefresh, func(context.Context) (any, error) { return load() })
}

func (c *snapshotCache) GetOrLoadContext(ctx context.Context, key string, load func() (any, error)) (snapshotCacheEntry, bool, error) {
	return c.GetOrLoadContextWithRefresh(ctx, key, false, load)
}

type reportLoadPhase string

const (
	reportLoadPhaseCache    reportLoadPhase = "cache"
	reportLoadPhaseLock     reportLoadPhase = "redis_lock"
	reportLoadPhaseSlot     reportLoadPhase = "report_slot"
	reportLoadPhaseDatabase reportLoadPhase = "sql"
	reportLoadPhaseResponse reportLoadPhase = "response"
)

func reportLoadRootError(err error) error {
	for {
		unwrapped := errors.Unwrap(err)
		if unwrapped == nil {
			return err
		}
		err = unwrapped
	}
}

func reportLoadErrorClass(err error) string {
	if err == nil {
		return ""
	}
	switch {
	case errors.Is(err, errReportQueueFull):
		return "queue_full"
	case usagestats.IsStatementTimeout(err):
		return "statement_timeout"
	case usagestats.IsStatementCanceledByRequest(err):
		return "statement_canceled_by_request"
	case errors.Is(err, context.DeadlineExceeded):
		return "deadline_exceeded"
	case errors.Is(err, context.Canceled):
		return "context_canceled"
	default:
		return fmt.Sprintf("%T", reportLoadRootError(err))
	}
}

func logReportLoadFailure(ctx context.Context, namespace string, forceRefresh bool, phase reportLoadPhase, total, queue, lockWait, slotWait, sqlDuration time.Duration, err error) {
	if err == nil {
		return
	}
	logger.FromContext(ctx).Error("admin report load failed",
		zap.String("report_family", namespace),
		zap.Bool("refresh", forceRefresh),
		zap.String("phase", string(phase)),
		zap.String("error_class", reportLoadErrorClass(err)),
		zap.Int64("total_ms", total.Milliseconds()),
		zap.Int64("queue_ms", queue.Milliseconds()),
		zap.Int64("lock_wait_ms", lockWait.Milliseconds()),
		zap.Int64("slot_wait_ms", slotWait.Milliseconds()),
		zap.Int64("sql_ms", sqlDuration.Milliseconds()),
	)
}

func acquireDashboardReportSource(ctx context.Context, name string) (context.Context, func(), error) {
	startedAt := time.Now()
	release, slotWait, err := acquireReportLoadSlots(ctx)
	if err != nil {
		logReportLoadFailure(ctx, name, usagestats.ShouldBypassUsageStatsCache(ctx), reportLoadPhaseSlot, time.Since(startedAt), slotWait, 0, slotWait, 0, err)
		return ctx, nil, err
	}
	sqlCtx, cancel := context.WithTimeout(ctx, reportCacheLoadTimeout)
	sqlStartedAt := time.Now()
	var once sync.Once
	return sqlCtx, func() {
		once.Do(func() {
			if err := sqlCtx.Err(); err != nil {
				logReportLoadFailure(ctx, name, usagestats.ShouldBypassUsageStatsCache(ctx), reportLoadPhaseDatabase, time.Since(startedAt), slotWait, 0, slotWait, time.Since(sqlStartedAt), err)
			}
			cancel()
			release()
		})
	}, nil
}

func runDashboardReportSection(ctx context.Context, namespace string, forceRefresh bool, load func(context.Context) error) error {
	startedAt := time.Now()
	err := load(ctx)
	if err != nil {
		logReportLoadFailure(ctx, namespace, forceRefresh, reportLoadPhaseDatabase, time.Since(startedAt), 0, 0, 0, 0, err)
	}
	return err
}

func (c *snapshotCache) loadReport(ctx context.Context, key string, forceRefresh bool, load func(context.Context) (any, error)) (snapshotCacheEntry, bool, error) {
	if err := ctx.Err(); err != nil {
		return snapshotCacheEntry{}, false, err
	}
	if c == nil || key == "" {
		payload, err := load(ctx)
		if err != nil {
			return snapshotCacheEntry{}, false, err
		}
		return snapshotCacheEntry{Payload: payload, ETag: buildETagFromAny(payload)}, false, nil
	}
	lookup := c.Get
	flight := key
	if forceRefresh {
		lookup = c.recentlyRefreshed
		flight = "refresh:" + key
	}
	if entry, ok := lookup(key); ok {
		return entry, true, nil
	}
	pending := c.sf.DoChan(flight, func() (result any, err error) {
		startedAt := time.Now()
		phase := reportLoadPhaseCache
		var lockWait, slotWait, sqlDuration time.Duration
		defer func() {
			if err != nil {
				logReportLoadFailure(ctx, c.namespace, forceRefresh, phase, time.Since(startedAt), lockWait+slotWait, lockWait, slotWait, sqlDuration, err)
			}
		}()
		defer usagestats.RecoverReportLoad(&err)
		managed := c.managesUsageStats()
		var loadCtx context.Context
		var cancel context.CancelFunc
		if managed {
			loadCtx, cancel = dashboardReportLoadContext(ctx, forceRefresh)
		} else {
			loadCtx, cancel = reportCacheLoadContext(ctx)
			if forceRefresh {
				loadCtx = usagestats.WithUsageStatsCacheBypass(loadCtx)
			}
		}
		defer cancel()
		startGen := c.currentRefreshGen(key)
		if entry, ok := lookup(key); ok {
			return snapshotCacheLoadResult{Entry: entry, Hit: true}, nil
		}
		if !forceRefresh {
			phase = reportLoadPhaseLock
			lockStartedAt := time.Now()
			if entry, ok := c.sharedGet(loadCtx, key); ok {
				lockWait = time.Since(lockStartedAt)
				stored, _ := c.setIfGenerationCurrent(key, startGen, entry.Payload)
				return snapshotCacheLoadResult{Entry: stored, Hit: true}, nil
			}
			lockCtx, cancelLockWait := reportQueueContext(loadCtx)
			lockKey, token, shared, hit, err := c.acquireReportLock(lockCtx, key)
			cancelLockWait()
			lockWait = time.Since(lockStartedAt)
			if err != nil {
				return nil, err
			}
			if hit {
				stored, _ := c.setIfGenerationCurrent(key, startGen, shared.Payload)
				return snapshotCacheLoadResult{Entry: stored, Hit: true}, nil
			}
			defer c.sharedUnlock(lockKey, token)
		}
		phase = reportLoadPhaseSlot
		if !managed {
			familySlots := c.loadSlots
			if familySlots == nil {
				familySlots = reportCacheSlotsForFamily(c.namespace)
			}
			slotStartedAt := time.Now()
			select {
			case familySlots <- struct{}{}:
				defer func() { <-familySlots }()
			case <-loadCtx.Done():
				return nil, loadCtx.Err()
			}
			slotWait = time.Since(slotStartedAt)
		}
		if err := loadCtx.Err(); err != nil {
			return nil, err
		}
		phase = reportLoadPhaseDatabase
		sqlStartedAt := time.Now()
		payload, err := load(loadCtx)
		sqlDuration = time.Since(sqlStartedAt)
		if err != nil {
			return nil, err
		}
		if err := loadCtx.Err(); err != nil {
			return nil, err
		}
		if forceRefresh {
			c.bumpRefreshGen(key)
			entry := c.Set(key, payload)
			c.markRefreshed(key)
			c.sharedSet(loadCtx, key, payload)
			return snapshotCacheLoadResult{Entry: entry}, nil
		}
		entry, published := c.setIfGenerationCurrent(key, startGen, payload)
		if published && c.currentRefreshGen(key) == startGen {
			c.sharedSet(loadCtx, key, payload)
		}
		return snapshotCacheLoadResult{Entry: entry}, nil
	})
	select {
	case <-ctx.Done():
		return snapshotCacheEntry{}, false, ctx.Err()
	case result := <-pending:
		if err := ctx.Err(); err != nil {
			return snapshotCacheEntry{}, false, err
		}
		if result.Err != nil {
			return snapshotCacheEntry{}, false, result.Err
		}
		loaded, ok := result.Val.(snapshotCacheLoadResult)
		if !ok {
			return snapshotCacheEntry{}, false, fmt.Errorf("invalid snapshot result %T", result.Val)
		}
		return loaded.Entry, loaded.Hit, nil
	}
}

func buildETagFromAny(payload any) string {
	raw, err := json.Marshal(payload)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "\"" + hex.EncodeToString(sum[:]) + "\""
}

func parseBoolQueryWithDefault(raw string, def bool) bool {
	value := strings.TrimSpace(strings.ToLower(raw))
	if value == "" {
		return def
	}
	switch value {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return def
	}
}
