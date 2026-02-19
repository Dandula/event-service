package config

import (
	"os"
	"strconv"
	"time"
)

type Config struct {
	DBUrl          string
	WorkersNumber  int
	RequestTimeout time.Duration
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

	return Config{
		DBUrl:          os.Getenv("DB_URL"),
		WorkersNumber:  workersNumber,
		RequestTimeout: time.Duration(requestTimeoutS) * time.Second,
	}
}
