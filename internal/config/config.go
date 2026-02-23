package config

import (
	"log/slog"
	"os"
	"strconv"
	"time"
)

type Config struct {
	DBUrl          string
	WorkersNumber  int
	RequestTimeout time.Duration
	LogLevel       slog.Level
	RateLimitRPS   float64
	RateLimitBurst int
	SwaggerEnabled bool
}

func Load() Config {
	workersNumber, _ := strconv.Atoi(os.Getenv("WORKERS_NUMBER"))
	if workersNumber == 0 {
		workersNumber = 3
	}

	requestTimeoutS, _ := strconv.Atoi(os.Getenv("REQUEST_TIMEOUT_S"))
	if requestTimeoutS == 0 {
		requestTimeoutS = 30
	}

	logLevel := slog.LevelInfo
	if os.Getenv("LOG_LEVEL") == "debug" {
		logLevel = slog.LevelDebug
	}

	rateLimitRPS, _ := strconv.ParseFloat(os.Getenv("RATE_LIMIT_RPS"), 64)
	if rateLimitRPS <= 0 {
		rateLimitRPS = 100
	}

	rateLimitBurst, _ := strconv.Atoi(os.Getenv("RATE_LIMIT_BURST"))
	if rateLimitBurst <= 0 {
		rateLimitBurst = 20
	}

	return Config{
		DBUrl:          os.Getenv("DB_URL"),
		WorkersNumber:  workersNumber,
		RequestTimeout: time.Duration(requestTimeoutS) * time.Second,
		LogLevel:       logLevel,
		RateLimitRPS:   rateLimitRPS,
		RateLimitBurst: rateLimitBurst,
		SwaggerEnabled: os.Getenv("SWAGGER_ENABLED") == "true",
	}
}
