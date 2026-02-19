package service

import (
	"context"
	"errors"
	"event-service/internal/domain"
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

type WorkerPool struct {
	repo       EventRepository
	log        *slog.Logger
	jobs       chan string
	numWorkers int
	wg         sync.WaitGroup
	cancel     context.CancelFunc
}

func NewWorkerPool(repo EventRepository, numWorkers int, log *slog.Logger) *WorkerPool {
	return &WorkerPool{
		repo:       repo,
		log:        log,
		jobs:       make(chan string, jobsBufferSize),
		numWorkers: numWorkers,
	}
}

func (p *WorkerPool) Start(ctx context.Context) {
	ctx, p.cancel = context.WithCancel(ctx)

	for i := range p.numWorkers {
		p.wg.Add(1)
		go p.worker(ctx, i)
	}

	p.log.Info("worker pool started", "workers", p.numWorkers)
}

func (p *WorkerPool) Stop() {
	p.cancel()
	p.wg.Wait()
	p.log.Info("worker pool stopped")
}

func (p *WorkerPool) Enqueue(ctx context.Context, eventID string) error {
	select {
	case p.jobs <- eventID:
		return nil
	default:
		return errors.New("jobs queue is full")
	}
}

func (p *WorkerPool) worker(ctx context.Context, id int) {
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

// simulateWork mimics real processing: takes 500ms–1s and fails with 20% probability.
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

func (p *WorkerPool) processEvent(ctx context.Context, workerID int, eventID string) {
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
		log.Error("event processing failed after retries", "error", err)
		return
	}

	if err = p.repo.UpdateStatus(ctx, eventID, domain.StatusDone); err != nil {
		log.Warn("status updating failed", "error", err)
	}

	log.Info("event processed successfully")
}
