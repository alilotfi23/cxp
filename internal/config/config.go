// Package config centralises configuration loading from environment variables.
package config

import (
	"log/slog"
	"os"
	"time"
)

// Config is the top-level application configuration.
type Config struct {
	Host            string
	Port            string
	DockerHost      string
	LogLevel        slog.Level
	ScrapeTimeout   time.Duration
	CollectInterval time.Duration
}

// Load reads configuration from environment variables with sensible defaults.
func Load() Config {
	return Config{
		Host:            getEnv("HOST", "0.0.0.0"),
		Port:            getEnv("PORT", "9090"),
		DockerHost:      getEnv("DOCKER_HOST", "unix:///var/run/docker.sock"),
		LogLevel:        logLevel(getEnv("LOG_LEVEL", "info")),
		ScrapeTimeout:   parseDuration(getEnv("SCRAPE_TIMEOUT", "10s"), 10*time.Second),
		CollectInterval: parseDuration(getEnv("COLLECT_INTERVAL", "15s"), 15*time.Second),
	}
}

// Addr returns "HOST:PORT".
func (c Config) Addr() string { return c.Host + ":" + c.Port }

func getEnv(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return fallback
}

func logLevel(s string) slog.Level {
	switch s {
	case "debug":
		return slog.LevelDebug
	case "warn":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

func parseDuration(s string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(s); err == nil {
		return d
	}
	return fallback
}
