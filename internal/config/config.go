package config

import (
	"os"
	"strconv"
)

type Config struct {
	DBUrl         string
	WorkersNumber int
}

func Load() Config {
	workersNumber, _ := strconv.Atoi(os.Getenv("WORKERS_NUMBER"))
	if workersNumber == 0 {
		workersNumber = 3
	}

	return Config{
		DBUrl:         os.Getenv("DB_URL"),
		WorkersNumber: workersNumber,
	}
}
