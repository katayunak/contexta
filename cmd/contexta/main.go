// Command contexta runs the Contexta API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"contexta/internal/ai"
	"contexta/internal/app"
	"contexta/internal/config"
	"contexta/internal/httpapi"
	"contexta/internal/store"
)

const version = "0.2.0-dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "contexta:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.LogLevel}))

	st, err := store.Open(cfg.DataDir, cfg.SeedDir)
	if err != nil {
		return err
	}
	opts := []app.Option{app.WithLogger(logger)}
	if !config.Loopback(cfg.Addr) {
		opts = append(opts, app.WithNonLoopbackListener())
	}
	provider, err := aiProvider(cfg)
	if err != nil {
		return err
	}
	if provider != nil {
		opts = append(opts, app.WithAI(provider, cfg.AITimeout))
	}
	svc := app.NewService(st, opts...)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if !config.Loopback(cfg.Addr) {
		logger.Warn("No sign-in: identities are simulated and approvals are not verified.", "addr", cfg.Addr)
	}
	if status := svc.AI(); status.Enabled {
		logger.Info("ai generation on", "provider", status.Provider, "model", status.Model, "timeout", cfg.AITimeout)
	} else {
		logger.Info("ai generation off", "hint", "set CONTEXTA_AI_PROVIDER to gemini or fake")
	}

	if err := svc.Check(ctx); err != nil {
		return fmt.Errorf("load data from %s: %w", cfg.DataDir, err)
	}
	if err := svc.CheckListener(ctx); err != nil {
		return fmt.Errorf("refusing to listen on %s: %w", cfg.Addr, err)
	}

	meta := httpapi.Meta{
		Version: version,
		Storage: httpapi.StorageMeta{
			Mode:  cfg.StorageMode,
			Label: "Local file storage",
			Description: "Data is stored as Markdown, YAML and JSON files in " + cfg.DataDir +
				". Nothing is synchronized with GitHub and no pull requests are created.",
			GitHubConfigured: false,
		},
	}

	// Requests run in a context that ends when shutdown starts, which
	// cancels running AI generations instead of waiting for them.
	baseCtx, cancelRequests := context.WithCancel(context.Background())
	defer cancelRequests()
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(svc, meta, logger),
		BaseContext:       func(net.Listener) context.Context { return baseCtx },
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second, // extended for generation requests
		WriteTimeout:      30 * time.Second, // extended for generation requests
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("contexta listening", "addr", cfg.Addr, "mode", cfg.StorageMode, "data", cfg.DataDir)
		serveErr <- srv.ListenAndServe()
	}()
	// Background role-instruction work stops before the server returns:
	// running generations are canceled and resumed after the next start.
	defer svc.Close()
	// Roles left without instructions for the active main context (a
	// shutdown interrupted them, or they failed) are generated again in the
	// background; starting never waits for the provider.
	if err := svc.ResumeRoleInstructions(ctx); err != nil {
		logger.Error("resume role instructions", "error", err)
	}

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.ShutdownTimeout)
	cancelRequests()
	svc.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}

// aiProvider builds the configured AI provider; nil while AI is off.
func aiProvider(cfg config.Config) (ai.Provider, error) {
	switch cfg.AIProvider {
	case config.AIGemini:
		g, err := ai.NewGemini(string(cfg.GeminiAPIKey), cfg.GeminiModel, ai.GeminiOptions{})
		if err != nil {
			return nil, err
		}
		return g, nil
	case config.AIFake:
		return ai.NewFake(), nil
	}
	return nil, nil
}
