package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"event-service/internal/domain"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

// --- Mocks ---

type mockEventService struct {
	createFn      func(ctx context.Context, event *domain.Event) error
	getByIDFn     func(ctx context.Context, id string) (*domain.Event, error)
	getByUserIDFn func(ctx context.Context, userID string) ([]*domain.Event, error)
	processFn     func(ctx context.Context, id string) (*domain.Event, error)
}

func (m *mockEventService) Create(ctx context.Context, event *domain.Event) error {
	if m.createFn != nil {
		return m.createFn(ctx, event)
	}
	return nil
}

func (m *mockEventService) GetByID(ctx context.Context, id string) (*domain.Event, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockEventService) GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error) {
	if m.getByUserIDFn != nil {
		return m.getByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockEventService) Process(ctx context.Context, id string) (*domain.Event, error) {
	if m.processFn != nil {
		return m.processFn(ctx, id)
	}
	return nil, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func setupEventRouter(svc EventService) *gin.Engine {
	r := gin.New()
	NewEventHandler(svc, discardLogger()).Register(r)
	return r
}

func doRequest(r *gin.Engine, method, path string, body any) *httptest.ResponseRecorder {
	var reqBody []byte
	if body != nil {
		reqBody, _ = json.Marshal(body)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(reqBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func newSampleEvent() *domain.Event {
	return &domain.Event{
		ID:        "event-1",
		UserID:    "user-1",
		Type:      "test.event",
		Payload:   []byte(`{"key":"value"}`),
		Status:    domain.StatusNew,
		CreatedAt: time.Now(),
	}
}

// --- POST /events ---

func TestCreateEvent_Success(t *testing.T) {
	svc := &mockEventService{
		createFn: func(ctx context.Context, event *domain.Event) error {
			return nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events", map[string]any{
		"user_id": "user-1",
		"type":    "test.event",
		"payload": map[string]string{"key": "value"},
	})

	assert.Equal(t, http.StatusCreated, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.NotEmpty(t, resp["id"])
	assert.Equal(t, "user-1", resp["user_id"])
	assert.Equal(t, "test.event", resp["type"])
	assert.Equal(t, "new", resp["status"])
}

func TestCreateEvent_MissingUserID(t *testing.T) {
	svc := &mockEventService{}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events", map[string]any{
		"type":    "test.event",
		"payload": map[string]string{"key": "value"},
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateEvent_MissingType(t *testing.T) {
	svc := &mockEventService{}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events", map[string]any{
		"user_id": "user-1",
		"payload": map[string]string{"key": "value"},
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateEvent_MissingPayload(t *testing.T) {
	svc := &mockEventService{}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events", map[string]any{
		"user_id": "user-1",
		"type":    "test.event",
	})

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestCreateEvent_ServiceError(t *testing.T) {
	svc := &mockEventService{
		createFn: func(ctx context.Context, event *domain.Event) error {
			return errors.New("db error")
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events", map[string]any{
		"user_id": "user-1",
		"type":    "test.event",
		"payload": map[string]string{"key": "value"},
	})

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- GET /events?user_id= ---

func TestGetEvents_Success(t *testing.T) {
	events := []*domain.Event{newSampleEvent(), newSampleEvent()}
	svc := &mockEventService{
		getByUserIDFn: func(ctx context.Context, userID string) ([]*domain.Event, error) {
			return events, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events?user_id=user-1", nil)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp []map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Len(t, resp, 2)
}

func TestGetEvents_EmptyResult(t *testing.T) {
	svc := &mockEventService{
		getByUserIDFn: func(ctx context.Context, userID string) ([]*domain.Event, error) {
			return nil, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events?user_id=user-1", nil)

	assert.Equal(t, http.StatusOK, w.Code)
	// Must be [] not null
	assert.JSONEq(t, `[]`, w.Body.String())
}

func TestGetEvents_MissingUserID(t *testing.T) {
	svc := &mockEventService{}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events", nil)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestGetEvents_ServiceError(t *testing.T) {
	svc := &mockEventService{
		getByUserIDFn: func(ctx context.Context, userID string) ([]*domain.Event, error) {
			return nil, errors.New("db error")
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events?user_id=user-1", nil)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- GET /events/:id ---

func TestGetEvent_Success(t *testing.T) {
	event := newSampleEvent()
	svc := &mockEventService{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events/event-1", nil)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "event-1", resp["id"])
}

func TestGetEvent_NotFound(t *testing.T) {
	svc := &mockEventService{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events/missing-id", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestGetEvent_ServiceError(t *testing.T) {
	svc := &mockEventService{
		getByIDFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, errors.New("db error")
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodGet, "/events/event-1", nil)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- POST /events/:id/process ---

func TestProcessEvent_Success(t *testing.T) {
	event := newSampleEvent()
	svc := &mockEventService{
		processFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return event, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events/event-1/process", nil)

	assert.Equal(t, http.StatusAccepted, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, "event-1", resp["id"])
}

func TestProcessEvent_NotFound(t *testing.T) {
	svc := &mockEventService{
		processFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, nil
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events/missing-id/process", nil)

	assert.Equal(t, http.StatusNotFound, w.Code)
}

func TestProcessEvent_ServiceError(t *testing.T) {
	svc := &mockEventService{
		processFn: func(ctx context.Context, id string) (*domain.Event, error) {
			return nil, errors.New("processing error")
		},
	}
	r := setupEventRouter(svc)

	w := doRequest(r, http.MethodPost, "/events/event-1/process", nil)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}
