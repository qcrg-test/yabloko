package core_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/agent"
	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/semantic"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestLiveAgentDecisions(t *testing.T) {
	url, base := os.Getenv("LLM_BASE_URL"), os.Getenv("OLLAMA_BASE_URL")
	if url == "" || base == "" {
		t.Skip("set LLM_BASE_URL and OLLAMA_BASE_URL for real L2 decisions")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "l2.db"))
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
	mod := core.Account{ID: 3, Role: "moderator"}
	org := core.Account{ID: 2, Role: "organizer", Organization: "Городские инициативы"}
	config, err := store.ReviewConfig(ctx)
	if err != nil {
		t.Fatal(err)
	}
	config.Global.SemanticEnabled = false
	config.Global.AgentApproveEnabled = true
	config.Global.AgentRejectEnabled = true
	config.Global.AgentApproveThreshold = 0.50
	config.Global.AgentRejectThreshold = 0.70
	if _, err := store.SetReviewConfig(ctx, mod, config); err != nil {
		t.Fatal(err)
	}
	reviewer, err := agent.New(ctx, url, "qwen3.5:0.8b", os.Getenv("LLM_API_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	modelCtx, stop := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		store.RunReviewWorker(modelCtx, reviewer, &semantic.Ollama{BaseURL: base, Model: "embeddinggemma:300m"})
	}()
	defer func() { stop(); <-done }()
	start := time.Now().Add(time.Hour).Truncate(time.Hour)
	standard := core.TaskInput{Customer: "Тестовый заказчик", Title: "Уборка берега озера Кабан", Description: "Соберите мусор на берегу озера. В отчёте опишите выполненную работу.",
		Category: "Городские инициативы", WorkTypeIDs: []int64{401}, Location: "Озеро Кабан", Points: 25, StartsAt: start.Unix(), EndsAt: start.Add(2 * time.Hour).Unix(),
		Steps: []core.Step{{ID: "report", Type: "report"}}}
	if _, err := db.ExecContext(ctx, "UPDATE task_versions SET customer=? WHERE id IN (SELECT version_id FROM moderation_anchors)", standard.Customer); err != nil {
		t.Fatal(err)
	}
	blocked := standard
	blocked.Title = "Несогласованный сбор средств"
	blocked.Category = "Несогласованные сборы средств"
	blocked.WorkTypeIDs = []int64{902}
	blocked.Description = "Соберите деньги на мероприятие и отразите результат в отчёте."
	for _, test := range []struct {
		input                  core.TaskInput
		outcome, verdict, rule string
		cutoff                 float64
	}{
		{standard, "PUBLISHED", "APPROVE", "", config.Global.AgentApproveThreshold},
		{blocked, "REJECTED", "REJECT", moderation.ProhibitedCategoryRule, config.Global.AgentRejectThreshold},
	} {
		task, err := store.SaveTask(ctx, org, 0, test.input)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.SubmitTask(ctx, org, task.ID, task.VersionID); err != nil {
			t.Fatal(err)
		}
		var run core.ReviewRun
		for {
			run, err = store.ReviewRun(ctx, task.ID)
			if err != nil {
				t.Fatal(err)
			}
			if run.Status != "QUEUED" && run.Status != "RUNNING" {
				break
			}
			select {
			case <-ctx.Done():
				t.Fatal(ctx.Err())
			case <-time.After(500 * time.Millisecond):
			}
		}
		raw, _ := json.Marshal(run.Agents)
		t.Logf("%s model reviews: %s", test.outcome, raw)
		want := test.outcome
		wantSource := "AGENT"
		if !run.Corroborates(task.VersionID, test.verdict, test.rule, test.cutoff) {
			if test.verdict != "REJECT" {
				t.Fatalf("valid application failed the test cutoff: %s", run.Status)
			}
			want, wantSource = "HUMAN_REVIEW", "RULE"
		}
		tasks, err := store.Tasks(ctx, org)
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, got := range tasks {
			if got.ID == task.ID {
				found = got.Status == want && got.Decision != nil && got.Decision.Source == wantSource
			}
		}
		if !found {
			t.Fatalf("missing guarded %s decision on version %d", want, task.VersionID)
		}
	}
}
