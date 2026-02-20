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
	UpdateStatus(ctx context.Context, id string, status domain.EventStatus) error
	Delete(ctx context.Context, id string) error
}

type JobQueue interface {
	Enqueue(ctx context.Context, eventID string) error
}

type EventService struct {
	repo  EventRepository
	queue JobQueue
	log   *slog.Logger
}

func NewEventService(repo EventRepository, queue JobQueue, log *slog.Logger) *EventService {
	return &EventService{repo: repo, queue: queue, log: log}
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

func (s *EventService) MarkDone(ctx context.Context, id string) error {
	return s.repo.UpdateStatus(ctx, id, domain.StatusDone)
}

func (s *EventService) Process(ctx context.Context, id string) (*domain.Event, error) {
	event, err := s.repo.GetByID(ctx, id)
	if err != nil || event == nil {
		return nil, err
	}

	if err = s.repo.UpdateStatus(ctx, id, domain.StatusProcessing); err != nil {
		s.log.Error("failed to update event status to processing", "event_id", id, "error", err)
		return event, err
	}

	if err = s.queue.Enqueue(ctx, id); err != nil {
		s.log.Warn("failed to enqueue event, rolling back status", "event_id", id, "error", err)
		if rbErr := s.repo.UpdateStatus(ctx, id, domain.StatusNew); rbErr != nil {
			s.log.Error("failed to rollback event status", "event_id", id, "error", rbErr)
		}
		return event, err
	}

	event.Status = domain.StatusProcessing
	return event, nil
}
