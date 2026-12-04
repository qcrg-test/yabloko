package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/qcrg-test/yabloko/internal/agent"
	"github.com/qcrg-test/yabloko/internal/api"
	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/reportverify"
	"github.com/qcrg-test/yabloko/internal/semantic"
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
	configured, err := configureReviewer(ctx)
	if err != nil {
		return err
	}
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
		if err := storage.SeedDemoCommunity(ctx, db, time.Now()); err != nil {
			return err
		}
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		return err
	}
	secret, err := storage.Secret(ctx, db, "attendance")
	if err != nil {
		return err
	}
	store := core.Store{DB: db, Now: time.Now, Policy: policy, QRSecret: secret, UploadDir: env("UPLOAD_DIR", "uploads"),
		ReportPolicy: reportverify.Policy{AllowApprove: env("REPORT_AUTO_APPROVE", "true") == "true",
			AllowReject: os.Getenv("REPORT_AUTO_REJECT") == "true"}}
	if demo {
		if err := store.SeedDemoReportTasks(ctx); err != nil {
			return err
		}
		photo, err := web.DemoImpactPhoto("park")
		if err == nil {
			defer photo.Close()
		}
		if err := store.SeedDemoImpact(ctx, photo); err != nil {
			return err
		}
		for _, fixture := range []struct{ title, image string }{
			{"Книжный обмен в библиотеке", "culture"},
			{"Соседская мастерская", "neighborhood"},
			{"Тёплый день в приюте", "volunteer"},
		} {
			photo, err := web.DemoImpactPhoto(fixture.image)
			if err != nil {
				continue
			}
			err = store.AddDemoImpactPhoto(ctx, fixture.title, photo)
			photo.Close()
			if err != nil {
				return err
			}
		}
	}
	if demo && os.Getenv("DEMO_REFERENCES_ENABLED") != "false" {
		if err := store.SeedDemoReferences(ctx); err != nil {
			return err
		}
	}
	remindersDone := make(chan struct{})
	go func() { defer close(remindersDone); store.RunReminders(ctx) }()
	defer func() { stop(); <-remindersDone }()
	workerDone := make(chan struct{})
	var reviewer moderation.Reviewer
	var reportReviewer reportverify.Reviewer
	var embedder *semantic.Ollama
	if configured != nil {
		reviewer = configured
		reportReviewer = configured
	}
	if os.Getenv("EMBEDDING_ENABLED") == "true" {
		embedder = &semantic.Ollama{BaseURL: env("OLLAMA_BASE_URL", "http://127.0.0.1:11434"), Model: env("EMBEDDING_MODEL", "embeddinggemma:300m")}
	}
	store.ReviewEnabled = reviewer != nil || embedder != nil
	if demo && os.Getenv("DEMO_REFERENCES_ENABLED") != "false" {
		if err := store.SeedDemoReviews(ctx, embedder != nil, reviewer != nil); err != nil {
			return err
		}
	}
	if store.ReviewEnabled {
		go func() {
			defer close(workerDone)
			store.RunReviewWorker(ctx, reviewer, embedder)
		}()
		defer func() { stop(); <-workerDone }()
	} else if err := store.ReleasePendingReviews(ctx); err != nil {
		return err
	}
	reportWorkerDone := make(chan struct{})
	go func() { defer close(reportWorkerDone); store.RunReportWorker(ctx, reportReviewer) }()
	defer func() { stop(); <-reportWorkerDone }()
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

func configureReviewer(ctx context.Context) (*agent.Reviewer, error) {
	if os.Getenv("LLM_ENABLED") != "true" {
		return nil, nil
	}
	provider := env("LLM_PROVIDER", "ollama")
	switch provider {
	case "aijuju":
		model := env("AIJUJU_MODEL", "qwen3.8-flash")
		reviewer, err := agent.NewAIJuju(ctx, model, os.Getenv("AIJUJU_API_KEY"))
		if err == nil {
			slog.Info("report verification configured", "provider", provider, "model", model, "vision", false)
		}
		return reviewer, err
	case "ollama":
		base := env("LLM_BASE_URL", "http://127.0.0.1:11434/v1")
		model := env("LLM_MODEL", "qwen3.5:0.8b")
		key := os.Getenv("LLM_API_KEY")
		reviewer, err := agent.New(ctx, base, model, key)
		if err != nil {
			slog.Warn("local moderation unavailable", "error", err)
			return nil, nil
		}
		ollama := strings.TrimRight(env("OLLAMA_BASE_URL", "http://127.0.0.1:11434"), "/")
		if os.Getenv("REPORT_VISION") != "false" && strings.TrimSuffix(strings.TrimRight(base, "/"), "/v1") == ollama {
			if err := reviewer.EnableLocalReportVision(ctx, base, key); err != nil {
				slog.Warn("local report images unavailable", "error", err)
			}
		}
		slog.Info("report verification configured", "provider", provider, "model", model, "vision", reviewer.SupportsReportImages())
		return reviewer, nil
	default:
		return nil, errors.New("LLM_PROVIDER must be ollama or aijuju")
	}
}
