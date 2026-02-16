package app

import (
	"context"
	"event-service/internal/repository/postgres"
	"event-service/internal/service"
	transporthttp "event-service/internal/transport/http"
	"event-service/internal/transport/http/handlers"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	server *http.Server
}

func New(pool *pgxpool.Pool, addr string) *App {
	// repos
	eventRepo := postgres.NewEventRepository(pool)

	// services
	eventService := service.NewEventService(eventRepo)

	// handlers
	healthHandler := handlers.NewHealthHandler()
	eventHandler := handlers.NewEventHandler(eventService)

	// router
	router := gin.New()
	router.Use(transporthttp.CommonMiddleware()...)

	healthHandler.Register(router)
	eventHandler.Register(router)

	return &App{
		server: &http.Server{
			Addr:    addr,
			Handler: router,
		},
	}
}

func (a *App) Run() error {
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	return a.server.Shutdown(ctx)
}
