package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Env    string `env:"APP_ENV" envDefault:"development"`
	HTTP   HTTPConfig
	DB     DBConfig
	Worker Worker
}

type HTTPConfig struct {
	Port         string        `env:"HTTP_PORT" envDefault:"8080"`
	ReadTimeout  time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"5s"`
	WriteTimeout time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"10s"`
	IdleTimeout  time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"60s"`
}

type DBConfig struct {
	URL string `env:"DATABASE_URL,required"`
}

type Worker struct {
	GoroutineNumber int           `env:"WORKER_CONCURRENCY" envDefault:"2"`
	BaseCheckDelay  time.Duration `env:"WORKER_POLL_INTERVAL" envDefault:"2s"`
	LockDuration    time.Duration `env:"WORKER_LOCK_DURATION" envDefault:"5m"`
	MaxTries        int           `env:"WORKER_MAX_ATTEMPTS" envDefault:"3"`
}

func Load() (*Config, error) {
	_ = godotenv.Load()

	cfg := Config{}

	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config error: %w", err)
	}

	return &cfg, nil
}
