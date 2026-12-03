package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/agent"
	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestLiveReviewThroughAPI(t *testing.T) {
	base, model := os.Getenv("LLM_BASE_URL"), os.Getenv("LLM_MODEL")
	if base == "" || model == "" {
		t.Skip("set LLM_BASE_URL and LLM_MODEL for live organizer application review")
	}
	db, err := storage.Open(t.Context(), filepath.Join(t.TempDir(), "review.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		t.Fatal(err)
	}
	reviewer, err := agent.New(t.Context(), base, model, os.Getenv("LLM_API_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	store := core.Store{DB: db, Now: time.Now, Policy: policy, ReviewEnabled: true}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); store.RunReviewWorker(ctx, reviewer, nil) }()
	defer func() { cancel(); <-done }()
	server := httptest.NewServer(New(store, true))
	defer server.Close()
	call := func(client *http.Client, method, path string, in any, status int, out any) {
		t.Helper()
		got, body, err := request(client, server.URL, method, path, in)
		if err != nil || got != status {
			t.Fatalf("%s %s => %d (%s), %v; want %d", method, path, got, body, err, status)
		}
		if out != nil {
			if err := json.Unmarshal(body, out); err != nil {
				t.Fatal(err)
			}
		}
	}
	login := func(id int) *http.Client {
		t.Helper()
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
		call(client, "POST", "/session", map[string]int{"user_id": id}, 200, nil)
		return client
	}
	organizer, moderator := login(2), login(3)
	var task core.Task
	call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик",
		Title: "Уборка берега озера Кабан", Description: "Соберите мусор на берегу озера. В отчёте опишите выполненную работу.",
		Category: "Городские инициативы", WorkTypeIDs: []int64{401}, Location: "Озеро Кабан", Points: 25,
		StartsAt: time.Now().Add(-time.Minute).Unix(), EndsAt: time.Now().Add(time.Hour).Unix(),
		Steps: []core.Step{{ID: "report", Type: "report"}},
	}, 200, &task)
	call(organizer, "POST", fmt.Sprintf("/tasks/%d/submit", task.ID), map[string]int64{"version_id": task.VersionID}, 200, nil)
	path := fmt.Sprintf("/moderation/tasks/%d/runs", task.ID)
	call(organizer, "GET", path, nil, 403, nil)
	var run core.ReviewRun
	for range 65 {
		call(moderator, "GET", path, nil, 200, &run)
		if run.Status != "QUEUED" && run.Status != "RUNNING" {
			break
		}
		time.Sleep(2 * time.Second)
	}
	if run.Status != "DONE" || run.Model != model || run.VersionID != task.VersionID || len(run.Agents) != 2 || run.RouteReason == "" || run.Automation == nil || len(run.Rules) != 6 || run.Rules[5].ID != "WORK_TYPES" || run.Rules[5].Status != "PASS" {
		t.Fatalf("unexpected real review: %+v", run)
	}
	for _, review := range run.Agents {
		if review.Status != "COMPLETE" || len(review.Events) == 0 || review.EvidenceID != review.Events[0].EvidenceID ||
			review.DurationMS == nil || *review.DurationMS <= 0 {
			t.Fatalf("missing observed tool evidence: %+v", review)
		}
		t.Logf("%s: %s using %s", review.Name, review.Verdict, review.Events[0].Tool)
	}
	var tasks []core.Task
	call(moderator, "GET", "/moderation/tasks", nil, 200, &tasks)
	if len(tasks) != 1 || tasks[0].Status != "HUMAN_REVIEW" {
		t.Fatalf("expected a manual decision after L2: %+v", tasks)
	}
}
