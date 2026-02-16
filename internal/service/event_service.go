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

type EventService struct {
	repo EventRepository
}

func NewEventService(repo EventRepository) *EventService {
	return &EventService{repo: repo}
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
