package stats

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestNew_InitialCountersAreZero(t *testing.T) {
	s := New()
	snap := s.Snapshot()

	assert.Equal(t, int64(0), snap.EventsEnqueued)
	assert.Equal(t, int64(0), snap.EventsProcessed)
	assert.Equal(t, int64(0), snap.EventsFailed)
	assert.Equal(t, int64(0), snap.QueueFullErrors)
}

func TestSnapshot_CountersReflectIncrements(t *testing.T) {
	s := New()

	for range 5 {
		s.IncEnqueued()
	}
	for range 3 {
		s.IncProcessed()
	}
	for range 2 {
		s.IncFailed()
	}
	for range 7 {
		s.IncQueueFull()
	}

	snap := s.Snapshot()
	assert.Equal(t, int64(5), snap.EventsEnqueued)
	assert.Equal(t, int64(3), snap.EventsProcessed)
	assert.Equal(t, int64(2), snap.EventsFailed)
	assert.Equal(t, int64(7), snap.QueueFullErrors)
}

func TestSnapshot_UptimeAndCollectedAt(t *testing.T) {
	s := New()
	before := time.Now()
	snap := s.Snapshot()
	after := time.Now()

	assert.GreaterOrEqual(t, snap.UptimeSeconds, 0.0)
	assert.WithinDuration(t, before, snap.CollectedAt, after.Sub(before)+time.Second)
}

func TestConcurrentIncrements(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	goroutines := 100

	for range goroutines {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.IncEnqueued()
			s.IncProcessed()
			s.IncFailed()
			s.IncQueueFull()
		}()
	}
	wg.Wait()

	snap := s.Snapshot()
	assert.Equal(t, int64(goroutines), snap.EventsEnqueued)
	assert.Equal(t, int64(goroutines), snap.EventsProcessed)
	assert.Equal(t, int64(goroutines), snap.EventsFailed)
	assert.Equal(t, int64(goroutines), snap.QueueFullErrors)
}
