package handlers

import (
	"event-service/internal/stats"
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
	c.JSON(http.StatusOK, h.stats.Snapshot())
}
