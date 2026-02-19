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

	return Config{
		DBUrl:          os.Getenv("DB_URL"),
		WorkersNumber:  workersNumber,
		RequestTimeout: time.Duration(requestTimeoutS) * time.Second,
		LogLevel:       logLevel,
	}
}
