package config_test

import (
	"log/slog"
	"testing"
	"time"

	"contexta/internal/config"
)

func env(values map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := values[k]
		return v, ok
	}
}

func TestDefaults(t *testing.T) {
	cfg, err := config.FromEnv(env(nil))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != "127.0.0.1:8080" || cfg.DataDir != ".contexta" || cfg.SeedDir != "seed" ||
		cfg.StorageMode != config.ModeLocal || cfg.LogLevel != slog.LevelInfo || cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("unexpected defaults %+v", cfg)
	}
}

func TestOverrides(t *testing.T) {
	cfg, err := config.FromEnv(env(map[string]string{
		"CONTEXTA_ADDR":             ":9090",
		"CONTEXTA_DATA_DIR":         "/var/lib/contexta",
		"CONTEXTA_SEED_DIR":         "off",
		"CONTEXTA_LOG_LEVEL":        "debug",
		"CONTEXTA_SHUTDOWN_TIMEOUT": "3s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Addr != ":9090" || cfg.DataDir != "/var/lib/contexta" || cfg.SeedDir != "" || cfg.LogLevel != slog.LevelDebug || cfg.ShutdownTimeout != 3*time.Second {
		t.Fatalf("overrides not applied: %+v", cfg)
	}
}

func TestRejectsUnimplementedGitHubModeAndBadValues(t *testing.T) {
	for name, values := range map[string]map[string]string{
		"github mode":   {"CONTEXTA_STORAGE_MODE": "github"},
		"unknown mode":  {"CONTEXTA_STORAGE_MODE": "s3"},
		"bad timeout":   {"CONTEXTA_SHUTDOWN_TIMEOUT": "soon"},
		"bad log level": {"CONTEXTA_LOG_LEVEL": "chatty"},
	} {
		if _, err := config.FromEnv(env(values)); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}
