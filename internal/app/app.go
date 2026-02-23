package app

import (
	"context"
	"event-service/docs"
	"event-service/internal/config"
	"event-service/internal/db"
	"event-service/internal/metrics"
	"event-service/internal/repository/postgres"
	"event-service/internal/service"
	"event-service/internal/stats"
	transporthttp "event-service/internal/transport/http"
	"event-service/internal/transport/http/handlers"
	"event-service/internal/worker"
	"event-service/pkg/logger"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

type App struct {
	server     *http.Server
	workerPool *worker.WPool
	log        *slog.Logger
}

func New(config config.Config, addr string, dbPool *pgxpool.Pool) *App {
	// logger
	log := logger.New(config.LogLevel)

	// repos
	eventRepo := postgres.NewEventRepository(dbPool)

	// stats
	statsStore := stats.New()

	// workers
	workerPool := worker.NewWorkerPool(config.WorkersNumber, statsStore, log)

	// services
	txManager := db.NewTxManager(dbPool)
	eventService := service.NewEventService(eventRepo, txManager, workerPool, log)
	workerPool.SetFinalizer(eventService)

	// prometheus
	metrics.MustRegister(statsStore, dbPool)

	// handlers
	healthHandler := handlers.NewHealthHandler(dbPool)
	eventHandler := handlers.NewEventHandler(eventService, log)
	statsHandler := handlers.NewStatsHandler(statsStore)

	// router
	router := gin.New()

	// Prometheus middleware tracks all routes (applied globally before route registration)
	router.Use(transporthttp.PrometheusMiddleware())

	// /health, /stats, /metrics, /swagger are registered without the common middleware chain
	healthHandler.Register(router)
	statsHandler.Register(router)
	router.GET("/metrics", gin.WrapH(promhttp.Handler()))
	if config.SwaggerEnabled {
		router.GET("/openapi.yaml", func(c *gin.Context) {
			c.Data(http.StatusOK, "application/yaml; charset=utf-8", docs.SwaggerYAML)
		})
		swaggerHandler := ginSwagger.WrapHandler(swaggerFiles.Handler, ginSwagger.URL("/openapi.yaml"))
		router.GET("/swagger/*any", func(c *gin.Context) {
			if c.Param("any") == "/" {
				c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
				return
			}
			swaggerHandler(c)
		})
	}

	api := router.Group("/")
	api.Use(transporthttp.CommonMiddleware(log, config.RequestTimeout, config.RateLimitRPS, config.RateLimitBurst)...)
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
