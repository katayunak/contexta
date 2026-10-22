package config_test

import (
	"fmt"
	"log/slog"
	"strings"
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

func TestAIIsOffByDefaultEvenWithAKey(t *testing.T) {
	cfg, err := config.FromEnv(env(map[string]string{"GEMINI_API_KEY": "k", "GEMINI_MODEL": "gemini-2.5-flash"}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIProvider != config.AIOff || cfg.GeminiAPIKey != "" || cfg.AITimeout != 300*time.Second {
		t.Fatalf("a key alone does not turn AI on: %+v", cfg)
	}
}

func TestGeminiNeedsAKeyAndAModel(t *testing.T) {
	cfg, err := config.FromEnv(env(map[string]string{
		"CONTEXTA_AI_PROVIDER": "gemini", "GEMINI_API_KEY": "secret-key", "GEMINI_MODEL": "gemini-2.5-flash", "CONTEXTA_AI_TIMEOUT": "90s",
	}))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.AIProvider != config.AIGemini || string(cfg.GeminiAPIKey) != "secret-key" || cfg.GeminiModel != "gemini-2.5-flash" || cfg.AITimeout != 90*time.Second {
		t.Fatalf("gemini configuration: %+v", cfg)
	}
	for _, printed := range []string{fmt.Sprintf("%v", cfg), fmt.Sprintf("%+v", cfg), fmt.Sprintf("%#v", cfg)} {
		if strings.Contains(printed, "secret-key") {
			t.Fatalf("the key must never be printed: %s", printed)
		}
	}

	for name, values := range map[string]map[string]string{
		"no key":       {"CONTEXTA_AI_PROVIDER": "gemini", "GEMINI_MODEL": "gemini-2.5-flash"},
		"blank key":    {"CONTEXTA_AI_PROVIDER": "gemini", "GEMINI_API_KEY": "  ", "GEMINI_MODEL": "gemini-2.5-flash"},
		"no model":     {"CONTEXTA_AI_PROVIDER": "gemini", "GEMINI_API_KEY": "k"},
		"unsafe model": {"CONTEXTA_AI_PROVIDER": "gemini", "GEMINI_API_KEY": "k", "GEMINI_MODEL": "../x"},
		"unknown":      {"CONTEXTA_AI_PROVIDER": "openai"},
		"bad timeout":  {"CONTEXTA_AI_PROVIDER": "fake", "CONTEXTA_AI_TIMEOUT": "soon"},
		"zero timeout": {"CONTEXTA_AI_TIMEOUT": "0s"},
		"huge timeout": {"CONTEXTA_AI_TIMEOUT": "2h"},
	} {
		_, err := config.FromEnv(env(values))
		if err == nil {
			t.Errorf("%s: expected an error", name)
			continue
		}
		if strings.Contains(err.Error(), "secret") {
			t.Errorf("%s: errors must not repeat values: %v", name, err)
		}
	}
	if cfg, err := config.FromEnv(env(map[string]string{"CONTEXTA_AI_PROVIDER": "Fake"})); err != nil || cfg.AIProvider != config.AIFake {
		t.Fatalf("the fake provider needs no key: %+v %v", cfg, err)
	}
}

func TestLoopback(t *testing.T) {
	for addr, want := range map[string]bool{
		"127.0.0.1:8080": true, "localhost:8080": true, "[::1]:8080": true,
		":8080": false, "0.0.0.0:8080": false, "192.168.1.5:8080": false, "contexta.example.com:443": false, "nonsense": false,
	} {
		if got := config.Loopback(addr); got != want {
			t.Errorf("Loopback(%q) = %v, want %v", addr, got, want)
		}
	}
}
