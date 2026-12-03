package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/qcrg-test/yabloko/internal/agent"
	"github.com/qcrg-test/yabloko/internal/api"
	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
	"github.com/qcrg-test/yabloko/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := storage.Open(ctx, env("DATABASE_PATH", "yabloko.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	demo := os.Getenv("DEMO_MODE") == "true"
	if demo {
		if err := storage.SeedDemo(ctx, db); err != nil {
			return err
		}
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		return err
	}
	store := core.Store{DB: db, Now: time.Now, Policy: policy}
	workerDone := make(chan struct{})
	if os.Getenv("LLM_ENABLED") == "true" {
		reviewer, err := agent.New(ctx, env("LLM_BASE_URL", "http://127.0.0.1:11434/v1"),
			env("LLM_MODEL", "qwen3:0.6b"), os.Getenv("LLM_API_KEY"))
		if err != nil {
			slog.Warn("local moderation unavailable", "error", err)
		} else {
			store.ReviewEnabled = true
			go func() {
				defer close(workerDone)
				store.RunReviewWorker(ctx, reviewer)
			}()
		}
	}
	if store.ReviewEnabled {
		defer func() { stop(); <-workerDone }()
	} else if err := store.ReleasePendingReviews(ctx); err != nil {
		return err
	}
	address := env("HTTP_ADDR", "127.0.0.1:8080")
	server := &http.Server{Addr: address, Handler: web.Serve(api.New(store, demo)),
		ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 20 * time.Second}
	result := make(chan error, 1)
	go func() {
		slog.Info("serving HTTP", "address", address, "demo", demo)
		result <- server.ListenAndServe()
	}()
	select {
	case err := <-result:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
