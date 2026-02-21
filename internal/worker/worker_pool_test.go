package worker

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Mocks ---

type mockFinalizer struct {
	mu     sync.Mutex
	called []string
	err    error
}

func (m *mockFinalizer) MarkDone(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.called = append(m.called, id)
	return m.err
}

type mockStats struct {
	enqueued  atomic.Int64
	processed atomic.Int64
	failed    atomic.Int64
	queueFull atomic.Int64
}

func (m *mockStats) IncEnqueued()  { m.enqueued.Add(1) }
func (m *mockStats) IncProcessed() { m.processed.Add(1) }
func (m *mockStats) IncFailed()    { m.failed.Add(1) }
func (m *mockStats) IncQueueFull() { m.queueFull.Add(1) }

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newPool(numWorkers int) (*WPool, *mockStats) {
	stats := &mockStats{}
	pool := NewWorkerPool(numWorkers, stats, discardLogger())
	return pool, stats
}

// --- Tests ---

func TestEnqueue_Success(t *testing.T) {
	pool, stats := newPool(2)

	err := pool.Enqueue(context.Background(), "event-1")
	require.NoError(t, err)
	assert.Equal(t, int64(1), stats.enqueued.Load())
}

func TestEnqueue_QueueFull(t *testing.T) {
	pool, stats := newPool(2)
	// Do NOT call Start — workers would drain the channel.
	// Fill the channel to capacity (jobsBufferSize = 10).
	for i := range jobsBufferSize {
		err := pool.Enqueue(context.Background(), "event-"+string(rune('0'+i)))
		require.NoError(t, err)
	}

	// 11th enqueue should fail.
	err := pool.Enqueue(context.Background(), "event-overflow")
	assert.EqualError(t, err, "jobs queue is full")
	assert.Equal(t, int64(1), stats.queueFull.Load())
}

func TestSetFinalizer(t *testing.T) {
	pool, _ := newPool(2)
	f := &mockFinalizer{}
	assert.NotPanics(t, func() {
		pool.SetFinalizer(f)
	})
}

func TestStartStop_NoDeadlock(t *testing.T) {
	pool, _ := newPool(2)
	pool.SetFinalizer(&mockFinalizer{})

	ctx := context.Background()
	pool.Start(ctx)

	done := make(chan struct{})
	go func() {
		pool.Stop()
		close(done)
	}()

	select {
	case <-done:
		// success
	case <-time.After(2 * time.Second):
		t.Fatal("Stop() deadlocked")
	}
}
