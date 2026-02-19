package handlers

import (
	"context"
	"event-service/internal/domain"
	"event-service/internal/transport/http/dto"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type EventService interface {
	Create(ctx context.Context, event *domain.Event) error
	GetByID(ctx context.Context, id string) (*domain.Event, error)
	GetByUserID(ctx context.Context, userID string) ([]*domain.Event, error)
	Process(ctx context.Context, id string) (*domain.Event, error)
}

type EventHandler struct {
	eventService EventService
	log          *slog.Logger
}

func NewEventHandler(eventService EventService, log *slog.Logger) *EventHandler {
	return &EventHandler{eventService: eventService, log: log}
}

func (h *EventHandler) Register(r gin.IRouter) {
	r.POST("/events", h.createEvent)
	r.GET("/events", h.getEvents)
	r.GET("/events/:id", h.getEvent)
	r.POST("/events/:id/process", h.process)
}

func (h *EventHandler) createEvent(c *gin.Context) {
	var req dto.CreateEventRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	event := toDomain(&req)
	if err := h.eventService.Create(c.Request.Context(), event); err != nil {
		h.log.Error("failed to create event", "error", err, "request_id", c.GetString("request_id"))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to create event"})
		return
	}

	c.JSON(http.StatusCreated, toEventResponse(event))
}

func (h *EventHandler) getEvents(c *gin.Context) {
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id query parameter is required"})
		return
	}

	events, err := h.eventService.GetByUserID(c.Request.Context(), userID)
	if err != nil {
		h.log.Error("failed to get events", "error", err, "user_id", userID, "request_id", c.GetString("request_id"))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get events"})
		return
	}

	c.JSON(http.StatusOK, toEventListResponse(events))
}

func (h *EventHandler) getEvent(c *gin.Context) {
	id := c.Param("id")

	event, err := h.eventService.GetByID(c.Request.Context(), id)
	if err != nil {
		h.log.Error("failed to get event", "error", err, "event_id", id, "request_id", c.GetString("request_id"))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to get event"})
		return
	}
	if event == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "event not found"})
		return
	}

	c.JSON(http.StatusOK, toEventResponse(event))
}

func (h *EventHandler) process(c *gin.Context) {
	id := c.Param("id")

	event, err := h.eventService.Process(c.Request.Context(), id)
	if event == nil && err == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "event not found"})
		return
	}
	if err != nil {
		h.log.Error("failed to process event", "error", err, "event_id", id, "request_id", c.GetString("request_id"))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "failed to process event"})
		return
	}

	c.JSON(http.StatusAccepted, toEventResponse(event))
}

func toDomain(r *dto.CreateEventRequest) *domain.Event {
	return &domain.Event{
		ID:        uuid.New().String(),
		UserID:    r.UserID,
		Type:      r.Type,
		Payload:   r.Payload,
		Status:    domain.StatusNew,
		CreatedAt: time.Now(),
	}
}

func toEventResponse(e *domain.Event) dto.EventResponse {
	return dto.EventResponse{
		ID:          e.ID,
		UserID:      e.UserID,
		Type:        e.Type,
		Payload:     e.Payload,
		Status:      string(e.Status),
		CreatedAt:   e.CreatedAt,
		ProcessedAt: e.ProcessedAt,
	}
}

func toEventListResponse(events []*domain.Event) []dto.EventResponse {
	result := make([]dto.EventResponse, 0, len(events))
	for _, event := range events {
		result = append(result, toEventResponse(event))
	}
	return result
}
