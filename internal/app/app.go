package app

import (
	"context"
	"event-service/internal/config"
	"event-service/internal/repository/postgres"
	"event-service/internal/service"
	transporthttp "event-service/internal/transport/http"
	"event-service/internal/transport/http/handlers"
	"event-service/pkg/logger"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

type App struct {
	server     *http.Server
	workerPool *service.WorkerPool
	log        *slog.Logger
}

func New(config config.Config, addr string, dbPool *pgxpool.Pool) *App {
	// logger
	log := logger.New(config.LogLevel)

	// repos
	eventRepo := postgres.NewEventRepository(dbPool)

	// workers
	workerPool := service.NewWorkerPool(eventRepo, config.WorkersNumber, log)

	// services
	eventService := service.NewEventService(eventRepo, workerPool, log)

	// handlers
	healthHandler := handlers.NewHealthHandler()
	eventHandler := handlers.NewEventHandler(eventService, log)

	// router
	router := gin.New()

	// /health is registered without logging middleware to avoid noise from frequent health checks
	healthHandler.Register(router)

	api := router.Group("/")
	api.Use(transporthttp.CommonMiddleware(log, config.RequestTimeout)...)
	eventHandler.Register(api)

	return &App{
		server: &http.Server{
			Addr:    addr,
			Handler: router,
		},
		workerPool: workerPool,
		log:        log,
	}
}

func (a *App) Run(ctx context.Context) error {
	a.workerPool.Start(ctx)
	a.log.Info("HTTP server starting", "addr", a.server.Addr)
	return a.server.ListenAndServe()
}

func (a *App) Shutdown(ctx context.Context) error {
	a.log.Info("shutting down")
	a.workerPool.Stop()
	return a.server.Shutdown(ctx)
}
