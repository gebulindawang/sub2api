//go:build integration

package repository

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/google/uuid"
	redisclient "github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

func TestOpenAIVideoStageStoreRedisCrossInstanceTTLAndQuota(t *testing.T) {
	require.NotNil(t, integrationRedis)
	clientA := redisclient.NewClient(integrationRedis.Options())
	clientB := redisclient.NewClient(integrationRedis.Options())
	t.Cleanup(func() {
		_ = clientA.Close()
		_ = clientB.Close()
	})

	cfg := OpenAIVideoStageStoreConfig{
		ChunkSize:          32 * 1024,
		MaxFileBytes:       256 * 1024,
		GlobalBudgetBytes:  1024 * 1024,
		TenantBudgetBytes:  150 * 1024,
		TenantMaxFiles:     4,
		GlobalMaxFiles:     16,
		TTLSeconds:         900,
		RateLimitPerWindow: 10,
	}
	storeA := newOpenAIVideoStageStore(clientA, false, cfg)
	storeB := newOpenAIVideoStageStore(clientB, false, cfg)
	tenant := service.OpenAIFileTenant{UserID: time.Now().UnixNano()}
	ctx := context.Background()
	prefix := strings.ReplaceAll(uuid.NewString(), "-", "")
	fileID := "file-stg-" + prefix + strings.Repeat("1", 32-len(prefix))
	payload := bytes.Repeat([]byte("video-stage-"), 7000)

	chunks, _, err := storeA.Put(ctx, tenant, fileID, bytes.NewReader(payload), int64(len(payload)), 15*time.Minute)
	require.NoError(t, err)
	var opened bytes.Buffer
	require.NoError(t, storeB.OpenToWriter(ctx, fileID, chunks, &opened))
	require.Equal(t, payload, opened.Bytes(), "a second Redis client must read the first client's staged chunks")

	for i := 0; i < chunks; i++ {
		ttl, err := clientB.TTL(ctx, buildVideoStageChunkKey(fileID, i)).Result()
		require.NoError(t, err)
		require.Greater(t, ttl, 14*time.Minute)
		require.LessOrEqual(t, ttl, 15*time.Minute)
	}

	blockedID := "file-stg-" + strings.Repeat("2", 32)
	_, _, err = storeB.Put(ctx, tenant, blockedID, bytes.NewReader(payload), int64(len(payload)), 15*time.Minute)
	require.ErrorIs(t, err, service.ErrOpenAIVideoStorageQuotaExceeded)
	require.NoError(t, storeB.Delete(ctx, tenant, fileID, chunks))
	_, err = clientA.Exists(ctx, buildVideoStageChunkKey(fileID, 0)).Result()
	require.NoError(t, err)
	_, _, err = storeB.Put(ctx, tenant, blockedID, bytes.NewReader(payload), int64(len(payload)), 15*time.Minute)
	require.NoError(t, err, "deletion by another client must release the shared quota")
	require.NoError(t, storeA.Delete(ctx, tenant, blockedID, chunks))

	expiringID := "file-stg-" + strings.Repeat("3", 32)
	chunks, _, err = storeA.Put(ctx, tenant, expiringID, bytes.NewReader(payload), int64(len(payload)), 2*time.Second)
	require.NoError(t, err)
	time.Sleep(2200 * time.Millisecond)
	err = storeB.OpenToWriter(ctx, expiringID, chunks, io.Discard)
	require.ErrorIs(t, err, service.ErrOpenAIFileNotFound)
	require.NoError(t, storeA.Delete(ctx, tenant, expiringID, chunks))
}
