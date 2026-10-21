// Package config loads server configuration from environment variables.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	ModeLocal  = "local"
	ModeGitHub = "github"
)

// AI providers.
const (
	AIOff    = "off"
	AIGemini = "gemini"
	AIFake   = "fake"
)

// Secret is a configuration value that must never be printed or logged.
type Secret string

func (Secret) String() string   { return "[redacted]" }
func (Secret) GoString() string { return "[redacted]" }

// MarshalText keeps the secret out of structured logs and JSON.
func (Secret) MarshalText() ([]byte, error) { return []byte("[redacted]"), nil }

type Config struct {
	Addr            string
	DataDir         string // persistent data; created on first start
	SeedDir         string // copied into DataDir when it is empty; "" disables seeding
	StorageMode     string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration

	AIProvider   string // off, gemini or fake
	GeminiAPIKey Secret
	GeminiModel  string
	AITimeout    time.Duration // one try of a generation: the size check and the answer
}

// geminiModel accepts model names such as gemini-2.5-flash, optionally
// prefixed with models/.
var geminiModel = regexp.MustCompile(`^(models/)?[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`)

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

	// AI is off unless chosen explicitly: a GEMINI_API_KEY in the
	// environment does not turn it on by itself. Nothing here needs the
	// network.
	cfg.AIProvider = strings.ToLower(get("CONTEXTA_AI_PROVIDER", AIOff))
	aiTimeout, err := time.ParseDuration(get("CONTEXTA_AI_TIMEOUT", "300s"))
	if err != nil || aiTimeout <= 0 || aiTimeout > 30*time.Minute {
		return Config{}, fmt.Errorf("CONTEXTA_AI_TIMEOUT must be a positive duration of at most 30m, such as 300s")
	}
	cfg.AITimeout = aiTimeout
	switch cfg.AIProvider {
	case AIOff, AIFake:
	case AIGemini:
		key, _ := lookup("GEMINI_API_KEY")
		cfg.GeminiAPIKey = Secret(strings.TrimSpace(key))
		cfg.GeminiModel = get("GEMINI_MODEL", "")
		switch {
		case cfg.GeminiAPIKey == "":
			return Config{}, fmt.Errorf("CONTEXTA_AI_PROVIDER=gemini needs GEMINI_API_KEY")
		case cfg.GeminiModel == "":
			return Config{}, fmt.Errorf("CONTEXTA_AI_PROVIDER=gemini needs GEMINI_MODEL, for example a Flash model listed for the free tier")
		case !geminiModel.MatchString(cfg.GeminiModel):
			return Config{}, fmt.Errorf("GEMINI_MODEL must be a model name such as gemini-2.5-flash")
		}
	default:
		return Config{}, fmt.Errorf("CONTEXTA_AI_PROVIDER must be %q, %q or %q", AIOff, AIGemini, AIFake)
	}
	return cfg, nil
}

// Loopback reports whether addr only listens on the local machine. An empty
// host (":8080") listens on every interface.
func Loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
