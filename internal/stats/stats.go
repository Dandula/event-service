package stats

import (
	"sync/atomic"
	"time"
)

// Stats holds concurrency-safe counters for worker pool metrics.
// Each counter uses atomic operations to avoid lock contention under high throughput.
type Stats struct {
	eventsEnqueued  atomic.Int64
	eventsProcessed atomic.Int64
	eventsFailed    atomic.Int64
	queueFullErrors atomic.Int64
	startedAt       time.Time
}

// Snapshot is a point-in-time copy of Stats returned by the /stats endpoint.
type Snapshot struct {
	EventsEnqueued  int64     `json:"events_enqueued"`
	EventsProcessed int64     `json:"events_processed"`
	EventsFailed    int64     `json:"events_failed"`
	QueueFullErrors int64     `json:"queue_full_errors"`
	UptimeSeconds   float64   `json:"uptime_seconds"`
	CollectedAt     time.Time `json:"collected_at"`
}

func New() *Stats {
	return &Stats{startedAt: time.Now()}
}

func (s *Stats) IncEnqueued()  { s.eventsEnqueued.Add(1) }
func (s *Stats) IncProcessed() { s.eventsProcessed.Add(1) }
func (s *Stats) IncFailed()    { s.eventsFailed.Add(1) }
func (s *Stats) IncQueueFull() { s.queueFullErrors.Add(1) }

// Snapshot reads all counters atomically and returns a consistent view.
// Individual counter reads are atomic; the aggregate snapshot is best-effort consistent.
func (s *Stats) Snapshot() Snapshot {
	now := time.Now()
	return Snapshot{
		EventsEnqueued:  s.eventsEnqueued.Load(),
		EventsProcessed: s.eventsProcessed.Load(),
		EventsFailed:    s.eventsFailed.Load(),
		QueueFullErrors: s.queueFullErrors.Load(),
		UptimeSeconds:   now.Sub(s.startedAt).Seconds(),
		CollectedAt:     now,
	}
}
