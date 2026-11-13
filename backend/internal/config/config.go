// Package config reads settings from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
)

type Config struct {
	Port string
	// Store is "postgres" or "memory".
	Store       string
	DatabaseURL string
	// AllowedOrigins lists browser origins allowed by CORS and the WebSocket
	// handshake. A single "*" allows any origin.
	AllowedOrigins []string
	// APIKey, when set, must be sent with every request.
	APIKey string
	// RateLimitRPS and RateLimitBurst limit POST /vehicles/location per
	// client IP. RateLimitRPS <= 0 turns rate limiting off.
	RateLimitRPS   float64
	RateLimitBurst int
	// TrustProxy uses X-Forwarded-For for the client IP. Only enable it when
	// the API sits behind a proxy that sets that header.
	TrustProxy bool
	// AlertOnRestrictedEntry raises an alert when a vehicle enters a
	// restricted zone even if no alert rule exists for it.
	AlertOnRestrictedEntry bool
}

func Load() (Config, error) {
	cfg := Config{
		Port:           env("PORT", "8080"),
		Store:          strings.ToLower(env("STORE", "postgres")),
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		AllowedOrigins: splitList(env("ALLOWED_ORIGINS", "*")),
		APIKey:         os.Getenv("API_KEY"),
	}

	var err error
	if cfg.RateLimitRPS, err = envFloat("RATE_LIMIT_RPS", 50); err != nil {
		return cfg, err
	}
	if cfg.RateLimitBurst, err = envInt("RATE_LIMIT_BURST", 100); err != nil {
		return cfg, err
	}
	if cfg.TrustProxy, err = envBool("TRUST_PROXY", false); err != nil {
		return cfg, err
	}
	if cfg.AlertOnRestrictedEntry, err = envBool("ALERT_ON_RESTRICTED_ENTRY", true); err != nil {
		return cfg, err
	}

	switch cfg.Store {
	case "memory":
	case "postgres":
		if cfg.DatabaseURL == "" {
			return cfg, errors.New("DATABASE_URL is required when STORE=postgres (set STORE=memory to run without a database)")
		}
	default:
		return cfg, fmt.Errorf("STORE must be postgres or memory, got %q", cfg.Store)
	}
	return cfg, nil
}

// OriginAllowed reports whether a browser origin may call the API.
func (c Config) OriginAllowed(origin string) bool {
	for _, allowed := range c.AllowedOrigins {
		if allowed == "*" || strings.EqualFold(allowed, origin) {
			return true
		}
	}
	return false
}

func env(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}

func splitList(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimRight(strings.TrimSpace(part), "/"); part != "" {
			out = append(out, part)
		}
	}
	return out
}

func envFloat(key string, fallback float64) (float64, error) {
	v := env(key, "")
	if v == "" {
		return fallback, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%s must be a number: %w", key, err)
	}
	return f, nil
}

func envInt(key string, fallback int) (int, error) {
	v := env(key, "")
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number: %w", key, err)
	}
	return n, nil
}

func envBool(key string, fallback bool) (bool, error) {
	v := env(key, "")
	if v == "" {
		return fallback, nil
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		return false, fmt.Errorf("%s must be true or false: %w", key, err)
	}
	return b, nil
}
