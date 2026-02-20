package service

import (
	"context"
	"event-service/internal/domain"
	"log/slog"
)

type EventRepository interface {
	Create(ctx context.Context, event *domain.Event) error
	CreateBatch(ctx context.Context, events []*domain.Event) error
	GetByID(ctx context.Context, id string) (*domain.Event, error)
	GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error)
	ClaimForProcessing(ctx context.Context, id string) (*domain.Event, error)
	UpdateStatus(ctx context.Context, id string, status domain.EventStatus) error
	Delete(ctx context.Context, id string) error
}

// TxManager runs fn inside a single DB transaction, rolling back on any error.
type TxManager interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

type JobQueue interface {
	Enqueue(ctx context.Context, eventID string) error
}

type EventService struct {
	repo      EventRepository
	queue     JobQueue
	txManager TxManager
	log       *slog.Logger
}

func NewEventService(repo EventRepository, txManager TxManager, queue JobQueue, log *slog.Logger) *EventService {
	return &EventService{repo: repo, queue: queue, txManager: txManager, log: log}
}

func (s *EventService) Create(ctx context.Context, event *domain.Event) error {
	return s.repo.Create(ctx, event)
}

func (s *EventService) GetByID(ctx context.Context, id string) (*domain.Event, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *EventService) GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error) {
	return s.repo.GetByUserID(ctx, userID)
}

// MarkDone transitions an event from processing → done inside a transaction.
func (s *EventService) MarkDone(ctx context.Context, id string) error {
	return s.txManager.Do(ctx, func(ctx context.Context) error {
		return s.repo.UpdateStatus(ctx, id, domain.StatusDone)
	})
}

// Process atomically claims an event (new → processing) via a single
// UPDATE...WHERE status='new' RETURNING, then enqueues it for background work.
// If Enqueue fails, the status is manually reverted (the channel is not transactional).
func (s *EventService) Process(ctx context.Context, id string) (*domain.Event, error) {
	var event *domain.Event

	err := s.txManager.Do(ctx, func(ctx context.Context) error {
		var err error
		event, err = s.repo.ClaimForProcessing(ctx, id)
		return err
	})
	if err != nil {
		return nil, err
	}

	if err = s.queue.Enqueue(ctx, id); err != nil {
		s.log.Warn("failed to enqueue event, rolling back status", "event_id", id, "error", err)
		if rbErr := s.repo.UpdateStatus(ctx, id, domain.StatusNew); rbErr != nil {
			s.log.Error("failed to rollback event status", "event_id", id, "error", rbErr)
		}
		return event, err
	}

	return event, nil
}
