package core_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/semantic"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestLiveSemanticDecisions(t *testing.T) {
	base := os.Getenv("OLLAMA_BASE_URL")
	if base == "" {
		t.Skip("set OLLAMA_BASE_URL for real semantic decisions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		t.Fatal(err)
	}
	store := core.Store{DB: db, Now: time.Now, Policy: policy, ReviewEnabled: true}
	if err := store.SeedDemoReferences(ctx); err != nil {
		t.Fatal(err)
	}
	if err := store.SeedDemoReferences(ctx); err != nil {
		t.Fatal(err)
	}
	var seedCount int
	if err := db.QueryRowContext(ctx, "SELECT COUNT(*) FROM moderation_anchors").Scan(&seedCount); err != nil || seedCount != 20 {
		t.Fatalf("seed count=%d, error=%v", seedCount, err)
	}
	organizer := core.Account{ID: 2, Role: "organizer", Organization: "Городские инициативы"}
	moderator := core.Account{ID: 3, Role: "moderator"}
	cfg, err := store.ReviewConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	cfg.Global.AuditRate = 1
	cfg, err = store.SetReviewConfig(ctx, moderator, cfg)
	if err != nil {
		t.Fatal(err)
	}
	workerCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		store.RunReviewWorker(workerCtx, nil, &semantic.Ollama{BaseURL: base, Model: "embeddinggemma:300m"})
	}()
	defer func() { stop(); <-done }()
	day := time.Now().Add(time.Hour).Truncate(time.Hour)
	standard := core.TaskInput{Customer: "Тестовый заказчик", Title: "Уборка берега озера Кабан", Description: "Соберите мусор на берегу озера. В отчёте опишите выполненную работу.",
		Category: "Городские инициативы", WorkTypeIDs: []int64{401}, Location: "Озеро Кабан", Points: 25, StartsAt: day.Unix(), EndsAt: day.Add(2 * time.Hour).Unix(),
		Steps: []core.Step{{ID: "report", Type: "report"}}}
	if _, err := db.ExecContext(ctx, "UPDATE task_versions SET customer=? WHERE id IN (SELECT version_id FROM moderation_anchors)", standard.Customer); err != nil {
		t.Fatal(err)
	}
	submit := func(input core.TaskInput) (core.Task, core.ReviewRun) {
		t.Helper()
		task, err := store.SaveTask(ctx, organizer, 0, input)
		if err != nil {
			t.Fatal(err)
		}
		task, err = store.SubmitTask(ctx, organizer, task.ID, task.VersionID)
		if err != nil {
			t.Fatal(err)
		}
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for {
			run, err := store.ReviewRun(ctx, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if run.Status != "QUEUED" && run.Status != "RUNNING" {
				return task, run
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-ticker.C:
			}
		}
	}
	exact, run := submit(standard)
	if run.Status != "DONE" || run.Semantic == nil || run.Semantic.SelectedVersionID == 0 || len(run.Agents) != 0 {
		t.Fatalf("semantic publication failed: %+v", run.Semantic)
	}
	if _, err := store.PublishedTask(ctx, exact.ID); err != nil {
		t.Fatal(err)
	}
	stats, err := store.ModerationStats(ctx)
	if err != nil || stats.PendingAudit != 1 || stats.SemanticPublications != 1 {
		t.Fatalf("audit stats=%+v error=%v", stats, err)
	}
	if _, err := store.SetReferenceTrust(ctx, moderator, exact.ID, core.ReferenceTrust{VersionID: exact.VersionID, Trusted: true}); err != core.ErrConflict {
		t.Fatalf("automatic publication became trusted: %v", err)
	}
	nearMiss := standard
	nearMiss.Points = 26
	nearMiss.StartsAt += 86400
	nearMiss.EndsAt += 86400
	near, nearRun := submit(nearMiss)
	if nearRun.Semantic == nil || len(nearRun.Semantic.Matches) == 0 || nearRun.Semantic.SelectedVersionID != 0 {
		t.Fatalf("near-miss evidence missing: %+v", nearRun.Semantic)
	}
	t.Logf("exact=%+v, near match=%+v", run.Semantic.Matches[0], nearRun.Semantic.Matches[0])
	if _, err := store.PublishedTask(ctx, near.ID); err != core.ErrMissing {
		t.Fatalf("near miss published: %v", err)
	}
	disabled := false
	cfg.Categories[standard.Category] = moderation.Overrides{SemanticEnabled: &disabled}
	newCfg, err := store.SetReviewConfig(ctx, moderator, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetReviewConfig(ctx, moderator, cfg); err != core.ErrConflict {
		t.Fatalf("stale config accepted: %v", err)
	}
	standard.StartsAt += 2 * 86400
	standard.EndsAt += 2 * 86400
	overridden, overrideRun := submit(standard)
	if overrideRun.Semantic == nil || overrideRun.Semantic.SettingsVersion != newCfg.Version || overrideRun.Semantic.SelectedVersionID != 0 {
		t.Fatalf("category settings ignored: %+v", overrideRun.Semantic)
	}
	if _, err := store.PublishedTask(ctx, overridden.ID); err != core.ErrMissing {
		t.Fatal(fmt.Errorf("disabled category published: %v", err))
	}
	if _, err := store.ConfirmAudit(ctx, moderator, exact.ID, exact.VersionID, "Проверил совпадение"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SetReferenceTrust(ctx, moderator, exact.ID, core.ReferenceTrust{VersionID: exact.VersionID, Trusted: true}); err != nil {
		t.Fatal(err)
	}
}
