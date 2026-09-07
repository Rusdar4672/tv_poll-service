package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	HTTPAddr      string
	PublicBaseURL string
	DatabaseURL   string
	RedisAddr     string
	RedisPassword string
	AdminToken    string
	SyncInterval  time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		HTTPAddr:      env("HTTP_ADDR", ":8080"),
		PublicBaseURL: strings.TrimRight(env("PUBLIC_BASE_URL", "http://localhost:8080"), "/"),
		DatabaseURL:   env("DATABASE_URL", "postgres://poll:poll@localhost:5432/tvpoll?sslmode=disable"),
		RedisAddr:     env("REDIS_ADDR", "localhost:6379"),
		RedisPassword: env("REDIS_PASSWORD", ""),
		AdminToken:    env("ADMIN_TOKEN", "changeme"),
		SyncInterval:  5 * time.Second,
	}

	if raw := os.Getenv("SYNC_INTERVAL_SEC"); raw != "" {
		sec, err := strconv.Atoi(raw)
		if err != nil || sec < 1 {
			return Config{}, fmt.Errorf("invalid SYNC_INTERVAL_SEC: %q", raw)
		}
		cfg.SyncInterval = time.Duration(sec) * time.Second
	}

	if cfg.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
