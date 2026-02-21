package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"event-service/internal/domain"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// --- Mocks ---

type mockRepo struct {
	createFn       func(ctx context.Context, event *domain.Event) error
	createBatchFn  func(ctx context.Context, events []*domain.Event) error
	getByIDFn      func(ctx context.Context, id string) (*domain.Event, error)
	getByUserIDFn  func(ctx context.Context, userID string) ([]*domain.Event, error)
	claimFn        func(ctx context.Context, id string) (*domain.Event, error)
	updateStatusFn func(ctx context.Context, id string, status domain.EventStatus) error
	deleteFn       func(ctx context.Context, id string) error
}

func (m *mockRepo) Create(ctx context.Context, event *domain.Event) error {
	if m.createFn != nil {
		return m.createFn(ctx, event)
	}
	return nil
}

func (m *mockRepo) CreateBatch(ctx context.Context, events []*domain.Event) error {
	if m.createBatchFn != nil {
		return m.createBatchFn(ctx, events)
	}
	return nil
}

func (m *mockRepo) GetByID(ctx context.Context, id string) (*domain.Event, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockRepo) GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error) {
	if m.getByUserIDFn != nil {
		return m.getByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockRepo) ClaimForProcessing(ctx context.Context, id string) (*domain.Event, error) {
	if m.claimFn != nil {
		return m.claimFn(ctx, id)
	}
	return nil, nil
}

func (m *mockRepo) UpdateStatus(ctx context.Context, id string, status domain.EventStatus) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(ctx, id, status)
	}
	return nil
}

func (m *mockRepo) Delete(ctx context.Context, id string) error {
	if m.deleteFn != nil {
		return m.deleteFn(ctx, id)
	}
	return nil
}

type passThroughTxManager struct{}

func (t *passThroughTxManager) Do(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type mockQueue struct {
	enqueueFn func(ctx context.Context, id string) error
}

func (m *mockQueue) Enqueue(ctx context.Context, id string) error {
	if m.enqueueFn != nil {
		return m.enqueueFn(ctx, id)
	}
	return nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newService(repo *mockRepo, queue *mockQueue) *EventService {
	return NewEventService(repo, &passThroughTxManager{}, queue, discardLogger())
}

func newTestEvent() *domain.Event {
	return &domain.Event{
		ID:        "test-id",
		UserID:    "user-1",
		Type:      "test.event",
		Payload:   []byte(`{"key":"value"}`),
		Status:    domain.StatusNew,
		CreatedAt: time.Now(),
	}
}

// --- Create tests ---

func TestCreate_Success(t *testing.T) {
	repo := &mockRepo{}
	svc := newService(repo, &mockQueue{})

	event := newTestEvent()
	err := svc.Create(context.Background(), event)

	require.NoError(t, err)
}

func TestCreate_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	repo := &mockRepo{
		createFn: func(ctx context.Context, event *domain.Event) error {
			return repoErr
		},
	}
	svc := newService(repo, &mockQueue{})

	err := svc.Create(context.Background(), newTestEvent())
	assert.ErrorIs(t, err, repoErr)
}

// --- GetByID tests ---

func TestGetByID_Found(t *testing.T) {
	event := newTestEvent()
	repo := &mockRepo{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
	}
	svc := newService(repo, &mockQueue{})

	got, err := svc.GetByID(context.Background(), "test-id")
	require.NoError(t, err)
	assert.Equal(t, event, got)
}

func TestGetByID_NotFound(t *testing.T) {
	repo := &mockRepo{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, nil
		},
	}
	svc := newService(repo, &mockQueue{})

	got, err := svc.GetByID(context.Background(), "missing-id")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestGetByID_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	repo := &mockRepo{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, repoErr
		},
	}
	svc := newService(repo, &mockQueue{})

	_, err := svc.GetByID(context.Background(), "test-id")
	assert.ErrorIs(t, err, repoErr)
}

// --- GetByUserID tests ---

func TestGetByUserID_ReturnsTwoEvents(t *testing.T) {
	events := []*domain.Event{newTestEvent(), newTestEvent()}
	repo := &mockRepo{
		getByUserIDFn: func(ctx context.Context, userID string) ([]*domain.Event, error) {
			return events, nil
		},
	}
	svc := newService(repo, &mockQueue{})

	got, err := svc.GetByUserID(context.Background(), "user-1")
	require.NoError(t, err)
	assert.Len(t, got, 2)
}

func TestGetByUserID_ReturnsEmptySlice(t *testing.T) {
	repo := &mockRepo{
		getByUserIDFn: func(ctx context.Context, userID string) ([]*domain.Event, error) {
			return []*domain.Event{}, nil
		},
	}
	svc := newService(repo, &mockQueue{})

	got, err := svc.GetByUserID(context.Background(), "user-1")
	require.NoError(t, err)
	assert.Empty(t, got)
}

// --- Process tests ---

func TestProcess_Success(t *testing.T) {
	event := newTestEvent()
	repo := &mockRepo{
		claimFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
	}
	queue := &mockQueue{
		enqueueFn: func(ctx context.Context, id string) error {
			return nil
		},
	}
	svc := newService(repo, queue)

	got, err := svc.Process(context.Background(), "test-id")
	require.NoError(t, err)
	assert.Equal(t, event, got)
}

func TestProcess_ClaimReturnsNil(t *testing.T) {
	repo := &mockRepo{
		claimFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, nil
		},
	}
	svc := newService(repo, &mockQueue{})

	got, err := svc.Process(context.Background(), "missing-id")
	require.NoError(t, err)
	assert.Nil(t, got)
}

func TestProcess_ClaimError(t *testing.T) {
	claimErr := errors.New("claim error")
	repo := &mockRepo{
		claimFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, claimErr
		},
	}
	svc := newService(repo, &mockQueue{})

	_, err := svc.Process(context.Background(), "test-id")
	assert.ErrorIs(t, err, claimErr)
}

func TestProcess_EnqueueFails_RollsBackStatus(t *testing.T) {
	event := newTestEvent()
	enqueueErr := errors.New("queue full")

	var rollbackStatus domain.EventStatus
	repo := &mockRepo{
		claimFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status domain.EventStatus) error {
			rollbackStatus = status
			return nil
		},
	}
	queue := &mockQueue{
		enqueueFn: func(ctx context.Context, id string) error {
			return enqueueErr
		},
	}
	svc := newService(repo, queue)

	got, err := svc.Process(context.Background(), "test-id")
	assert.ErrorIs(t, err, enqueueErr)
	assert.NotNil(t, got)
	assert.Equal(t, domain.StatusNew, rollbackStatus)
}

func TestProcess_EnqueueFails_RollbackAlsoErrors_ReturnsOriginalError(t *testing.T) {
	event := newTestEvent()
	enqueueErr := errors.New("queue full")
	rollbackErr := errors.New("rollback failed")

	repo := &mockRepo{
		claimFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
		updateStatusFn: func(ctx context.Context, id string, status domain.EventStatus) error {
			return rollbackErr
		},
	}
	queue := &mockQueue{
		enqueueFn: func(ctx context.Context, id string) error {
			return enqueueErr
		},
	}
	svc := newService(repo, queue)

	_, err := svc.Process(context.Background(), "test-id")
	assert.ErrorIs(t, err, enqueueErr)
}

// --- MarkDone tests ---

func TestMarkDone_Success(t *testing.T) {
	var calledWithStatus domain.EventStatus
	repo := &mockRepo{
		updateStatusFn: func(ctx context.Context, id string, status domain.EventStatus) error {
			calledWithStatus = status
			return nil
		},
	}
	svc := newService(repo, &mockQueue{})

	err := svc.MarkDone(context.Background(), "test-id")
	require.NoError(t, err)
	assert.Equal(t, domain.StatusDone, calledWithStatus)
}

func TestMarkDone_RepoError(t *testing.T) {
	repoErr := errors.New("db error")
	repo := &mockRepo{
		updateStatusFn: func(ctx context.Context, id string, status domain.EventStatus) error {
			return repoErr
		},
	}
	svc := newService(repo, &mockQueue{})

	err := svc.MarkDone(context.Background(), "test-id")
	assert.ErrorIs(t, err, repoErr)
}
