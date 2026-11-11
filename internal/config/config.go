package config

import (
	"fmt"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

type Config struct {
	Env  string `env:"APP_ENV" envDefault:"development"`
	HTTP HTTPConfig
	DB   DBConfig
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

func Load() (*Config, error) {
	// Игнорируем ошибку, если файла .env нет на диске (например, в Docker/Production переменные заданы в самой ОС)
	_ = godotenv.Load()

	cfg := Config{}

	// В env.Parse обязательно передаём указатель &cfg, чтобы библиотека могла записать значения
	if err := env.Parse(&cfg); err != nil {
		return nil, fmt.Errorf("parsing config error: %w", err)
	}

	return &cfg, nil
}
