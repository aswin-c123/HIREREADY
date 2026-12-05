// Package config reads the API's settings from the environment (and ../../.env in dev).
package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr         string
	DatabaseURL  string
	JWTSecret    []byte
	RunnerURL    string
	InternalAuth string // shared secret for server-to-server auth calls from apps/web
}

// Load reads .env from the repo root when present, then the process environment.
func Load() (Config, error) {
	for _, p := range []string{".env", "../../.env", filepath.Join("..", "..", "..", ".env")} {
		if _, err := os.Stat(p); err == nil {
			_ = godotenv.Load(p)
			break
		}
	}
	c := Config{
		Addr:        get("API_ADDR", ":8080"),
		DatabaseURL: os.Getenv("DATABASE_URL"),
		JWTSecret:   []byte(os.Getenv("API_JWT_SECRET")),
		RunnerURL:   get("RUNNER_URL", "http://127.0.0.1:8090"),
	}
	c.InternalAuth = string(c.JWTSecret)
	if c.DatabaseURL == "" {
		return c, errors.New("DATABASE_URL is not set")
	}
	if len(c.JWTSecret) < 32 {
		return c, errors.New("API_JWT_SECRET must be at least 32 characters")
	}
	return c, nil
}

func get(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
