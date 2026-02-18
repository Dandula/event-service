package app

import (
	"context"
	"event-service/internal/config"
	"event-service/internal/repository/postgres"
	"event-service/internal/service"
	transporthttp "event-service/internal/transport/http"
	"event-service/internal/transport/http/handlers"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	server     *http.Server
	workerPool *service.WorkerPool
}

func New(config config.Config, addr string, dbPool *pgxpool.Pool) *App {
	// repos
	eventRepo := postgres.NewEventRepository(dbPool)

	// workers
	workerPool := service.NewWorkerPool(eventRepo, config.WorkersNumber)

	// services
	eventService := service.NewEventService(eventRepo, workerPool)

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
		workerPool: workerPool,
	}
}

func (a *App) Run(ctx context.Context) error {
	a.workerPool.Start(ctx)
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	a.workerPool.Stop()
	return a.server.Shutdown(ctx)
}
