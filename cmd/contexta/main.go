// Command contexta runs the Contexta API server.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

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
	svc := app.NewService(st)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := svc.Check(ctx); err != nil {
		return fmt.Errorf("load data from %s: %w", cfg.DataDir, err)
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

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           httpapi.New(svc, meta, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	serveErr := make(chan error, 1)
	go func() {
		logger.Info("contexta listening", "addr", cfg.Addr, "mode", cfg.StorageMode, "data", cfg.DataDir)
		serveErr <- srv.ListenAndServe()
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
	}

	logger.Info("shutting down", "timeout", cfg.ShutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}
	return nil
}
