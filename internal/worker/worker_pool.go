package worker

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

const (
	jobsBufferSize = 10
	maxRetries     = 3
	retryBaseDelay = 500 * time.Millisecond
)

// EventFinalizer is called by the worker pool after successful processing
// to finalize the event's state. Implemented by the service layer.
type EventFinalizer interface {
	MarkDone(ctx context.Context, eventID string) error
}

// EventStats records worker pool metrics. Implemented by the stats layer.
type EventStats interface {
	IncEnqueued()
	IncProcessed()
	IncFailed()
	IncQueueFull()
}

type WPool struct {
	finalizer  EventFinalizer
	stats      EventStats
	log        *slog.Logger
	jobs       chan string
	numWorkers int
	wg         sync.WaitGroup
	cancel     context.CancelFunc
}

func NewWorkerPool(numWorkers int, stats EventStats, log *slog.Logger) *WPool {
	return &WPool{
		stats:      stats,
		log:        log,
		jobs:       make(chan string, jobsBufferSize),
		numWorkers: numWorkers,
	}
}

// SetFinalizer breaks the circular dependency: service → pool (JobQueue),
// pool → service (EventFinalizer). Called in app wiring after both are constructed.
func (p *WPool) SetFinalizer(f EventFinalizer) {
	p.finalizer = f
}

func (p *WPool) Start(ctx context.Context) {
	ctx, p.cancel = context.WithCancel(ctx)

	for i := range p.numWorkers {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}

	p.log.Info("worker pool started", "workers", p.numWorkers)
}

func (p *WPool) Stop() {
	p.cancel()
	p.wg.Wait()
	p.log.Info("worker pool stopped")
}

func (p *WPool) Enqueue(ctx context.Context, eventID string) error {
	select {
	case p.jobs <- eventID:
		p.stats.IncEnqueued()
		return nil
	default:
		p.stats.IncQueueFull()
		return errors.New("jobs queue is full")
	}
}

func (p *WPool) worker(ctx context.Context, id int) {
	defer p.wg.Done()

	p.log.Info("worker started", "worker_id", id)

	for {
		select {
		case <-ctx.Done():
			p.log.Info("worker stopped", "worker_id", id)
			return
		case eventID := <-p.jobs:
			p.processEvent(ctx, id, eventID)
		}
	}
}

// simulateWork mimics real processing: takes 500ms–1s and fails with 50% probability.
func simulateWork(ctx context.Context) error {
	duration := 500*time.Millisecond + time.Duration(rand.N(500))*time.Millisecond
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(duration):
	}
	if rand.Float32() < 0.5 {
		return errors.New("simulated processing failure")
	}
	return nil
}

func (p *WPool) processEvent(ctx context.Context, workerID int, eventID string) {
	log := p.log.With("worker_id", workerID, "event_id", eventID)
	log.Info("processing event")

	var err error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		if err = simulateWork(ctx); err == nil {
			break
		}

		if ctx.Err() != nil {
			log.Warn("context cancelled, aborting processing")
			return
		}

		log.Warn("processing attempt failed", "attempt", attempt, "error", err)

		if attempt < maxRetries {
			delay := retryBaseDelay * time.Duration(attempt)
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}

	if err != nil {
		p.stats.IncFailed()
		log.Error("event processing failed after retries", "error", err)
		return
	}

	if err = p.finalizer.MarkDone(ctx, eventID); err != nil {
		log.Warn("failed to mark event as done", "error", err)
	} else {
		p.stats.IncProcessed()
	}

	log.Info("event processed successfully")
}
