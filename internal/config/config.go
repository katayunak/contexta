// Package config loads server configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"
)

const (
	ModeLocal  = "local"
	ModeGitHub = "github"
)

type Config struct {
	Addr            string
	DataDir         string // persistent data; created on first start
	SeedDir         string // copied into DataDir when it is empty; "" disables seeding
	StorageMode     string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
}

// Load reads configuration from the process environment.
func Load() (Config, error) {
	return FromEnv(os.LookupEnv)
}

// FromEnv reads configuration through lookup, which makes it testable.
func FromEnv(lookup func(string) (string, bool)) (Config, error) {
	get := func(key, fallback string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	cfg := Config{
		// Bound to loopback by default: there is no authentication yet.
		Addr:        get("CONTEXTA_ADDR", "127.0.0.1:8080"),
		DataDir:     get("CONTEXTA_DATA_DIR", ".contexta"),
		SeedDir:     get("CONTEXTA_SEED_DIR", "seed"),
		StorageMode: get("CONTEXTA_STORAGE_MODE", ModeLocal),
	}
	if strings.EqualFold(cfg.SeedDir, "off") {
		cfg.SeedDir = ""
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(get("CONTEXTA_LOG_LEVEL", "info"))); err != nil {
		return Config{}, fmt.Errorf("CONTEXTA_LOG_LEVEL: %w", err)
	}

	timeout, err := time.ParseDuration(get("CONTEXTA_SHUTDOWN_TIMEOUT", "10s"))
	if err != nil || timeout <= 0 {
		return Config{}, fmt.Errorf("CONTEXTA_SHUTDOWN_TIMEOUT must be a positive duration such as 10s")
	}
	cfg.ShutdownTimeout = timeout

	switch cfg.StorageMode {
	case ModeLocal:
	case ModeGitHub:
		return Config{}, fmt.Errorf("CONTEXTA_STORAGE_MODE=github is not implemented yet; use %q", ModeLocal)
	default:
		return Config{}, fmt.Errorf("CONTEXTA_STORAGE_MODE must be %q", ModeLocal)
	}
	return cfg, nil
}
