package requestcapture

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type captureBarrierStore struct {
	*memoryStore
	entered         chan struct{}
	release         chan struct{}
	once            sync.Once
	saves           atomic.Int64
	fail            atomic.Bool
	maintenance     chan struct{}
	maintenanceOnce sync.Once
}

func (store *captureBarrierStore) SaveTask(ctx context.Context, target *Task) error {
	err := store.memoryStore.SaveTask(ctx, target)
	if err == nil && target.Requests == 2 {
		store.maintenanceOnce.Do(func() { close(store.maintenance) })
	}
	return err
}

func (store *captureBarrierStore) SaveRecord(ctx context.Context, record *Record) error {
	if record.RequestID == "barrier" {
		store.once.Do(func() { close(store.entered) })
		select {
		case <-store.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	store.saves.Add(1)
	if store.fail.Load() {
		return errors.New("synthetic record storage failure")
	}
	return store.memoryStore.SaveRecord(ctx, record)
}

func blockedCaptureManager(t *testing.T) (*Manager, *captureBarrierStore, *Task, func()) {
	t.Helper()
	store := &captureBarrierStore{memoryStore: newMemoryStore(), entered: make(chan struct{}), release: make(chan struct{}), maintenance: make(chan struct{})}
	manager, err := New(store, t.TempDir(), Config{Enabled: true, QuotaMiB: 1024, RetentionDays: 7})
	require.NoError(t, err)
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(store.release) }) }
	t.Cleanup(func() { release(); manager.Close() })
	target := task(t, manager, "user", 1, false)
	barrier := manager.Begin(Meta{UserID: 1, RequestID: "barrier"})
	require.NotNil(t, barrier)
	barrier.ClientRequest([]byte("{}"), "application/json", nil)
	barrier.Finish(502)
	select {
	case <-store.entered:
	case <-time.After(time.Second):
		t.Fatal("capture worker did not reach storage barrier")
	}
	return manager, store, target, release
}

func TestCaptureCongestionTerminalOrdering(t *testing.T) {
	for _, terminalAfter := range []bool{false, true} {
		t.Run(fmt.Sprint("terminal_after_congestion_", terminalAfter), func(t *testing.T) {
			manager, store, target, release := blockedCaptureManager(t)
			session := manager.Begin(Meta{UserID: 1, RequestID: "congested"})
			require.NotNil(t, session)
			expected := cap(manager.queue) + 512
			part := Part{Name: "000001-client_response.txt", Stage: "client_response", ContentType: "text/event-stream"}
			if !terminalAfter {
				session.MarkError("synthetic_error")
			}
			for index := 0; index < expected; index++ {
				session.send(part, []byte("data: {\"delta\":\"x\"}\n\n"), false)
			}
			if terminalAfter {
				session.MarkError("synthetic_error")
			}
			session.send(part, nil, true)
			require.Greater(t, session.pending.Load(), int64(cap(manager.queue)))
			require.LessOrEqual(t, len(manager.queue), MaxSessions)
			manager.maintenance()
			session.mu.Lock()
			closed, failed := session.closed, session.failed
			session.mu.Unlock()
			require.False(t, closed)
			require.False(t, failed)
			session.Finish(502)
			release()
			drain(t, manager)
			rows, err := manager.Records(context.Background(), target.ID, "congested", false, 10, 0)
			require.NoError(t, err)
			require.Len(t, rows, 1)
			require.True(t, rows[0].IsError)
			require.False(t, rows[0].Partial, rows[0].Reason)
			require.Equal(t, expected, strings.Count(partsText(t, manager, rows[0]), "\"delta\":\"x\""))
			session.Finish(200)
			manager.Close()
			require.EqualValues(t, 2, store.saves.Load())
			require.LessOrEqual(t, manager.Stats().PeakBufferBytes, BufferLimit)
			require.Nil(t, session.eventHead)
			require.Nil(t, session.eventTail)
		})
	}
}

func TestCaptureCongestionConcurrentShutdown(t *testing.T) {
	manager, store, _, release := blockedCaptureManager(t)
	session := manager.Begin(Meta{UserID: 1, RequestID: "shutdown"})
	require.NotNil(t, session)
	part := Part{Name: "000001-client_response.txt", Stage: "client_response", ContentType: "text/event-stream"}
	for index := 0; index < cap(manager.queue)+512; index++ {
		session.send(part, []byte("data: [DONE]\n\n"), false)
	}
	session.send(part, nil, true)
	session.MarkError("synthetic_error")
	session.Finish(502)
	var group sync.WaitGroup
	for index := 0; index < 8; index++ {
		group.Add(1)
		go func() { defer group.Done(); manager.Close() }()
	}
	release()
	group.Wait()
	require.Zero(t, manager.Stats().ActiveRequests)
	require.EqualValues(t, 1<<20, manager.Stats().BufferBytes)
	require.EqualValues(t, 2, store.saves.Load())
	require.Empty(t, manager.queue)
	require.Nil(t, session.eventHead)
	require.Nil(t, session.eventTail)
}

func TestCaptureCongestionStorageFailureReleasesBudget(t *testing.T) {
	manager, store, _, release := blockedCaptureManager(t)
	session := manager.Begin(Meta{UserID: 1})
	require.NotNil(t, session)
	for index := 0; index < cap(manager.queue)+512; index++ {
		session.send(Part{Name: "000001-client_response.txt", Stage: "client_response", ContentType: "text/event-stream"}, []byte("data: {}\n\n"), false)
	}
	session.Finish(502)
	store.fail.Store(true)
	release()
	drain(t, manager)
	require.True(t, manager.Stats().StorageError)
	require.Zero(t, manager.Stats().UsedBytes)
	require.Nil(t, session.eventHead)
	require.Nil(t, session.eventTail)
}

func TestCaptureCongestionDelayedTerminalAfterMaintenance(t *testing.T) {
	manager, store, target, release := blockedCaptureManager(t)
	session := manager.Begin(Meta{UserID: 1, RequestID: "delayed"})
	require.NotNil(t, session)
	part := Part{Name: "000001-client_response.txt", Stage: "client_response", ContentType: "text/event-stream"}
	for index := 0; index < cap(manager.queue)+512; index++ {
		session.send(part, []byte("data: {}\n\n"), false)
	}
	session.send(part, nil, true)
	release()
	require.Eventually(t, func() bool { return session.pending.Load() == 0 }, time.Second, time.Millisecond)
	probe := manager.Begin(Meta{UserID: 1, RequestID: "post-drain-probe"})
	require.NotNil(t, probe)
	probe.ClientRequest([]byte("{}"), "application/json", nil)
	probe.Finish(502)
	require.Eventually(t, func() bool { return probe.pending.Load() == 0 }, time.Second, time.Millisecond)
	manager.signal()
	select {
	case <-store.maintenance:
	case <-time.After(time.Second):
		t.Fatal("capture worker did not persist the post-drain probe during maintenance")
	}
	session.mu.Lock()
	closed := session.closed
	session.mu.Unlock()
	require.False(t, closed)
	session.MarkError("late_terminal")
	session.Finish(502)
	drain(t, manager)
	rows, err := manager.Records(context.Background(), target.ID, "delayed", false, 10, 0)
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.False(t, rows[0].Partial, rows[0].Reason)
	require.Equal(t, "late_terminal", rows[0].ErrorCode)
	require.EqualValues(t, 3, store.saves.Load())
}

func TestCaptureCongestionMaxSessions(t *testing.T) {
	manager, store, target, release := blockedCaptureManager(t)
	sessions := make([]*Session, 0, MaxSessions-1)
	for index := 1; index < MaxSessions; index++ {
		session := manager.Begin(Meta{UserID: 1, RequestID: fmt.Sprint(index)})
		require.NotNil(t, session)
		session.ClientRequest([]byte("{}"), "application/json", nil)
		session.Finish(502)
		sessions = append(sessions, session)
	}
	require.Equal(t, MaxSessions, manager.Stats().ActiveRequests)
	require.Equal(t, MaxSessions-1, len(manager.queue))
	require.Nil(t, manager.Begin(Meta{UserID: 1}))
	require.LessOrEqual(t, manager.Stats().PeakBufferBytes, BufferLimit)
	release()
	drain(t, manager)
	rows, err := manager.Records(context.Background(), target.ID, "", false, MaxSessions+1, 0)
	require.NoError(t, err)
	require.Len(t, rows, MaxSessions)
	for _, record := range rows {
		require.True(t, record.IsError)
		require.False(t, record.Partial, record.Reason)
	}
	manager.Close()
	require.EqualValues(t, MaxSessions, store.saves.Load())
	require.Zero(t, manager.Stats().ActiveRequests)
	require.EqualValues(t, 1<<20, manager.Stats().BufferBytes)
	require.Empty(t, manager.queue)
	for _, session := range sessions {
		require.Nil(t, session.eventHead)
		require.Nil(t, session.eventTail)
	}
}

func TestCaptureCongestionWebSocketTurnBarriers(t *testing.T) {
	for _, terminalFirst := range []bool{false, true} {
		t.Run(fmt.Sprint("terminal_first_", terminalFirst), func(t *testing.T) {
			manager, store, target, release := blockedCaptureManager(t)
			session := manager.Begin(Meta{UserID: 1, RequestID: "websocket", Protocol: "websocket"})
			require.NotNil(t, session)
			turns := 2
			expected := make(map[int][]string, turns)
			for turn := 0; turn < turns; turn++ {
				session.ClientFrame([]byte("{\"type\":\"response.create\"}"))
				terminal := []byte(fmt.Sprintf("{\"type\":\"response.failed\",\"id\":\"terminal-turn-%d\"}", turn+1))
				if terminalFirst && turn == 0 {
					session.Frame("client_response", 0, terminal)
				} else {
					part := Part{Name: "999999-congestion.txt", Stage: "client_response", Turn: turn + 1, ContentType: "text/event-stream"}
					for index := 0; index < cap(manager.queue)+512; index++ {
						value := fmt.Sprintf("turn-%d-event-%04d", turn+1, index)
						expected[turn+1] = append(expected[turn+1], value)
						payload := fmt.Sprintf("data: {\"delta\":%q}\n\n", value)
						session.send(part, []byte(payload), false)
					}
					session.send(part, nil, true)
					session.Frame("client_response", 0, terminal)
				}
				session.Frame("client_response", 0, terminal)
			}
			session.Finish(101)
			release()
			drain(t, manager)
			rows, err := manager.Records(context.Background(), target.ID, "websocket", false, 10, 0)
			require.NoError(t, err)
			require.Len(t, rows, turns)
			seen := make(map[int]bool, turns)
			for _, record := range rows {
				require.True(t, record.IsError)
				require.False(t, record.Partial, record.Reason)
				require.False(t, seen[record.Turn])
				seen[record.Turn] = true
				body := partsText(t, manager, record)
				require.Equal(t, 1, strings.Count(body, fmt.Sprintf("terminal-turn-%d", record.Turn)))
				require.NotContains(t, body, fmt.Sprintf("terminal-turn-%d", turns+1-record.Turn))
				var deltas []string
				for _, line := range strings.Split(body, "\n") {
					if !strings.HasPrefix(line, "data:") {
						continue
					}
					var event map[string]string
					require.NoError(t, json.Unmarshal([]byte(strings.TrimPrefix(line, "data:")), &event))
					if value, ok := event["delta"]; ok {
						deltas = append(deltas, value)
					}
				}
				require.Equal(t, expected[record.Turn], deltas)
			}
			require.True(t, seen[1])
			require.True(t, seen[2])
			require.EqualValues(t, turns+1, store.saves.Load())
		})
	}
}

func TestCaptureCongestionMemoryBudgetAndCleanup(t *testing.T) {
	manager, _, target, release := blockedCaptureManager(t)
	session := manager.Begin(Meta{UserID: 1, RequestID: "budget"})
	require.NotNil(t, session)
	part := Part{Name: "000001-client_response.txt", Stage: "client_response", ContentType: "text/event-stream"}
	payload := []byte("data: {\"delta\":\"" + strings.Repeat("x", ChunkSize-25) + "\"}\n\n")
	for index := 0; index < 4096; index++ {
		session.send(part, payload, false)
		session.mu.Lock()
		failed := session.failed
		session.mu.Unlock()
		if failed {
			break
		}
	}
	session.mu.Lock()
	failed, reason := session.failed, session.reason
	session.mu.Unlock()
	require.True(t, failed)
	require.Equal(t, "buffer_limit", reason)
	require.LessOrEqual(t, manager.Stats().PeakBufferBytes, BufferLimit)
	require.NoError(t, manager.Stop(context.Background(), target.ID))
	session.Finish(502)
	release()
	drain(t, manager)
	require.NoError(t, manager.Delete(context.Background(), target.ID))
	require.Zero(t, manager.Stats().UsedBytes)
	require.Nil(t, session.eventHead)
	require.Nil(t, session.eventTail)
}

func TestCaptureCongestionConcurrentStreamCloseAndShutdown(t *testing.T) {
	manager, _, _, release := blockedCaptureManager(t)
	session := manager.Begin(Meta{UserID: 1})
	require.NotNil(t, session)
	stream := session.NewStream("client_response", 0, 0, "text/event-stream", nil)
	var group sync.WaitGroup
	for index := 0; index < 8; index++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for iteration := 0; iteration < 512; iteration++ {
				_, _ = stream.Write([]byte("data: {}\n\n"))
			}
			_ = stream.Close()
			session.Finish(502)
		}()
	}
	group.Add(1)
	go func() { defer group.Done(); manager.Close() }()
	release()
	group.Wait()
	require.Zero(t, manager.Stats().ActiveRequests)
	require.EqualValues(t, 1<<20, manager.Stats().BufferBytes)
	require.Empty(t, manager.queue)
	require.Nil(t, session.eventHead)
	require.Nil(t, session.eventTail)
	require.Empty(t, session.streams)
}
