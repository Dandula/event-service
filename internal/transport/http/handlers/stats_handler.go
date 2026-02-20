package handlers

import (
	"event-service/internal/stats"
	dto "event-service/internal/transport/http/dto"
	"net/http"

	"github.com/gin-gonic/gin"
)

type StatsProvider interface {
	Snapshot() stats.Snapshot
}

type StatsHandler struct {
	stats StatsProvider
}

func NewStatsHandler(s StatsProvider) *StatsHandler {
	return &StatsHandler{stats: s}
}

func (h *StatsHandler) Register(r gin.IRouter) {
	r.GET("/stats", h.getStats)
}

func (h *StatsHandler) getStats(c *gin.Context) {
	c.JSON(http.StatusOK, toStatsResponse(h.stats.Snapshot()))
}

func toStatsResponse(s stats.Snapshot) dto.StatsResponse {
	return dto.StatsResponse{
		EventsEnqueued:  s.EventsEnqueued,
		EventsProcessed: s.EventsProcessed,
		EventsFailed:    s.EventsFailed,
		QueueFullErrors: s.QueueFullErrors,
		UptimeSeconds:   s.UptimeSeconds,
		CollectedAt:     s.CollectedAt,
	}
}
