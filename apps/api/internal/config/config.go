// Package config reads the API's settings from the environment (and ../../.env in dev).
package config

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/joho/godotenv"
)

type Config struct {
	Addr          string
	DatabaseURL   string
	JWTSecret     []byte
	RunnerURL     string
	BrainURL      string // the interview AI service (apps/brain)
	VoiceURL      string // the speech service (apps/voice); only its health is checked here
	MaxInterviews int    // interviews that may run at once; the GPU serves one at a time
	InternalAuth  string // shared secret for server-to-server auth calls from apps/web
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
		Addr:          get("API_ADDR", ":8080"),
		DatabaseURL:   os.Getenv("DATABASE_URL"),
		JWTSecret:     []byte(os.Getenv("API_JWT_SECRET")),
		RunnerURL:     get("RUNNER_URL", "http://127.0.0.1:8090"),
		BrainURL:      get("BRAIN_URL", "http://127.0.0.1:8200"),
		VoiceURL:      get("VOICE_URL", "http://127.0.0.1:8100"),
		MaxInterviews: atoi(get("INTERVIEW_MAX_ACTIVE", "1"), 1),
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

func atoi(s string, def int) int {
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return def
		}
		n = n*10 + int(r-'0')
	}
	if n < 1 {
		return def
	}
	return n
}
