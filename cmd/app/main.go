package main

import (
	"context"
	"event-service/internal/app"
	"event-service/internal/config"
	"event-service/internal/db"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
)

func init() {
	if err := godotenv.Load(); err != nil {
		log.Println("No .env file found")
	}
}

func main() {
	cfg := config.Load()

	dbPool, err := db.NewPool(cfg)
	if err != nil {
		log.Fatal(err)
	}
	defer dbPool.Close()

	application := app.New(cfg, ":"+os.Getenv("APP_PORT"), dbPool)

	go func() {
		if err := application.Run(context.Background()); err != nil && err != http.ErrServerClosed {
			log.Fatal(err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_ = application.Shutdown(ctx)
}
