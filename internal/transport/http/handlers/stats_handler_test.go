package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"event-service/internal/stats"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type mockStatsProvider struct {
	snapshot stats.Snapshot
}

func (m *mockStatsProvider) Snapshot() stats.Snapshot {
	return m.snapshot
}

func setupStatsRouter(provider StatsProvider) *gin.Engine {
	r := gin.New()
	NewStatsHandler(provider).Register(r)
	return r
}

type mockPinger struct{ err error }

func (m *mockPinger) Ping(_ context.Context) error { return m.err }

func setupHealthRouter(p Pinger) *gin.Engine {
	r := gin.New()
	NewHealthHandler(p).Register(r)
	return r
}

func TestGetStats_ReturnsSnapshot(t *testing.T) {
	collectedAt := time.Now().UTC().Truncate(time.Second)
	provider := &mockStatsProvider{
		snapshot: stats.Snapshot{
			EventsEnqueued:  10,
			EventsProcessed: 8,
			EventsFailed:    2,
			QueueFullErrors: 1,
			UptimeSeconds:   42.5,
			CollectedAt:     collectedAt,
		},
	}
	r := setupStatsRouter(provider)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(10), resp["events_enqueued"])
	assert.Equal(t, float64(8), resp["events_processed"])
	assert.Equal(t, float64(2), resp["events_failed"])
	assert.Equal(t, float64(1), resp["queue_full_errors"])
	assert.Equal(t, 42.5, resp["uptime_seconds"])
}

func TestGetStats_ZeroValues(t *testing.T) {
	provider := &mockStatsProvider{snapshot: stats.Snapshot{}}
	r := setupStatsRouter(provider)

	req := httptest.NewRequest(http.MethodGet, "/stats", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)

	var resp map[string]any
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &resp))
	assert.Equal(t, float64(0), resp["events_enqueued"])
	assert.Equal(t, float64(0), resp["events_processed"])
	assert.Equal(t, float64(0), resp["events_failed"])
	assert.Equal(t, float64(0), resp["queue_full_errors"])
}

func TestHealth_ReturnsOK(t *testing.T) {
	r := setupHealthRouter(&mockPinger{})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"status":"ok","db":"ok"}`, w.Body.String())
}

func TestHealth_DBDown_Returns503(t *testing.T) {
	r := setupHealthRouter(&mockPinger{err: context.DeadlineExceeded})

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusServiceUnavailable, w.Code)
}
