package service

import (
	"context"
	"event-service/internal/domain"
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
}

func NewEventService(repo EventRepository, queue JobQueue) *EventService {
	return &EventService{repo: repo, queue: queue}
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

func (s *EventService) Process(ctx context.Context, id string) (*domain.Event, error) {
	event, err := s.repo.GetByID(ctx, id)
	if err != nil || event == nil {
		return nil, err
	}

	if err = s.repo.UpdateStatus(ctx, id, domain.StatusProcessing); err != nil {
		return event, err
	}

	if err = s.queue.Enqueue(ctx, id); err != nil {
		_ = s.repo.UpdateStatus(ctx, id, domain.StatusNew)
		return event, err
	}

	event.Status = domain.StatusProcessing
	return event, nil
}
