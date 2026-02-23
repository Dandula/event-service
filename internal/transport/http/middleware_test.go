package http

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func init() {
	gin.SetMode(gin.TestMode)
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func stubHandler(status int, body string) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.String(status, body)
	}
}

// --- RequestIDMiddleware ---

func TestRequestIDMiddleware_HeaderProvided(t *testing.T) {
	r := gin.New()
	r.Use(RequestIDMiddleware())
	r.GET("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "my-request-id")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, "my-request-id", w.Header().Get("X-Request-ID"))
}

func TestRequestIDMiddleware_HeaderMissing_GeneratesUUID(t *testing.T) {
	r := gin.New()
	r.Use(RequestIDMiddleware())
	r.GET("/", func(c *gin.Context) {
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	id := w.Header().Get("X-Request-ID")
	assert.NotEmpty(t, id)
	// UUID format: 8-4-4-4-12 hex chars
	assert.Regexp(t, `^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`, id)
}

// --- LoggingMiddleware ---

func TestLoggingMiddleware_2xx(t *testing.T) {
	r := gin.New()
	r.Use(LoggingMiddleware(discardLogger()))
	r.GET("/", stubHandler(http.StatusOK, "ok"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestLoggingMiddleware_4xx(t *testing.T) {
	r := gin.New()
	r.Use(LoggingMiddleware(discardLogger()))
	r.GET("/", stubHandler(http.StatusBadRequest, "bad request"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusBadRequest, w.Code)
}

func TestLoggingMiddleware_5xx(t *testing.T) {
	r := gin.New()
	r.Use(LoggingMiddleware(discardLogger()))
	r.GET("/", stubHandler(http.StatusInternalServerError, "error"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
}

// --- RecoveryMiddleware ---

func TestRecoveryMiddleware_PanicReturns500(t *testing.T) {
	r := gin.New()
	r.Use(RecoveryMiddleware(discardLogger()))
	r.GET("/", func(c *gin.Context) {
		panic("test panic")
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.JSONEq(t, `{"error":"internal server error"}`, w.Body.String())
}

func TestRecoveryMiddleware_NoPanic_PassesThrough(t *testing.T) {
	r := gin.New()
	r.Use(RecoveryMiddleware(discardLogger()))
	r.GET("/", stubHandler(http.StatusOK, "ok"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

// --- TimeoutMiddleware ---

func TestTimeoutMiddleware_HandlerReturnsImmediately(t *testing.T) {
	r := gin.New()
	r.Use(TimeoutMiddleware(1 * time.Second))
	r.GET("/", stubHandler(http.StatusOK, "ok"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.Equal(t, http.StatusOK, w.Code)
}

func TestTimeoutMiddleware_ContextCancelledAfterTimeout(t *testing.T) {
	var ctxErr error

	r := gin.New()
	r.Use(TimeoutMiddleware(10 * time.Millisecond))
	r.GET("/", func(c *gin.Context) {
		time.Sleep(200 * time.Millisecond)
		ctxErr = c.Request.Context().Err()
		c.Status(http.StatusOK)
	})

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	require.Error(t, ctxErr)
	assert.ErrorIs(t, ctxErr, context.DeadlineExceeded)
}

// --- CommonMiddleware ---

func TestCommonMiddleware_ReturnsSliceOfFive(t *testing.T) {
	mw := CommonMiddleware(discardLogger(), 30*time.Second, 100, 20)
	assert.Len(t, mw, 5)
}

func TestCommonMiddleware_SetsRequestIDHeader(t *testing.T) {
	r := gin.New()
	r.Use(CommonMiddleware(discardLogger(), 30*time.Second, 100, 20)...)
	r.GET("/", stubHandler(http.StatusOK, "ok"))

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	assert.NotEmpty(t, w.Header().Get("X-Request-ID"))
}
