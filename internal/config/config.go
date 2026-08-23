package config

import (
	"errors"
	"os"
	"time"
)

type Config struct {
	DatabasePath, Address string
	SessionTTL            time.Duration
}

func Load() (Config, error) {
	c := Config{DatabasePath: env("YANGQUAN_DB", "yangquan.db"), Address: env("YANGQUAN_ADDR", ":8080"), SessionTTL: 12 * time.Hour}
	if raw := os.Getenv("YANGQUAN_SESSION_TTL"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d <= 0 {
			return Config{}, errors.New("invalid YANGQUAN_SESSION_TTL")
		}
		c.SessionTTL = d
	}
	return c, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
