package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type API struct {
	Port            int
	ShutdownTimeout time.Duration
}

func LoadAPI() (API, error) {
	cfg := API{Port: 8080, ShutdownTimeout: 10 * time.Second}
	if value, ok := os.LookupEnv("HTTP_PORT"); ok {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			return API{}, fmt.Errorf("HTTP_PORT must be an integer from 1 to 65535")
		}
		cfg.Port = port
	}
	if value, ok := os.LookupEnv("SHUTDOWN_TIMEOUT"); ok {
		timeout, err := time.ParseDuration(value)
		if err != nil || timeout <= 0 {
			return API{}, fmt.Errorf("SHUTDOWN_TIMEOUT must be a positive Go duration")
		}
		cfg.ShutdownTimeout = timeout
	}
	return cfg, nil
}
