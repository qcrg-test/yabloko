package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func request(client *http.Client, base, method, path string, body any) (int, []byte, error) {
	var raw []byte
	if body != nil {
		var err error
		raw, err = json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
	}
	req, err := http.NewRequest(method, base+"/api/v1"+path, bytes.NewReader(raw))
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer resp.Body.Close()
	out, err := io.ReadAll(resp.Body)
	return resp.StatusCode, out, err
}

func TestOfflineScenario(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "state.db")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	clock := func() time.Time { return now }
	policy, err := moderation.DemoPolicy()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(core.Store{DB: db, Now: clock, Policy: policy}, true))
	defer srv.Close()
	call := func(client *http.Client, method, path string, in any, status int, out any) {
		t.Helper()
		got, body, err := request(client, srv.URL, method, path, in)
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
		jar, err := cookiejar.New(nil)
		if err != nil {
			t.Fatal(err)
		}
		client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
		call(client, "POST", "/session", map[string]int{"user_id": id}, 200, nil)
		return client
	}
	resident, organizer, moderator := login(1), login(2), login(3)
	call(srv.Client(), "GET", "/tasks", nil, 401, nil)
	var capped core.Task
	call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик", Title: "Заявка на доработку", Description: "Описание", Category: "Городские инициативы", WorkTypeIDs: []int64{401},
		Location: "Казань", Points: 101, StartsAt: now.Add(-time.Hour).Unix(), EndsAt: now.Add(time.Hour).Unix(),
		Steps: []core.Step{{ID: "report", Type: "report"}}}, 200, &capped)
	cappedURL := fmt.Sprintf("/tasks/%d", capped.ID)
	call(organizer, "POST", cappedURL+"/submit", map[string]int64{"version_id": capped.VersionID}, 200, &capped)
	if capped.Status != "CHANGES_REQUESTED" || capped.Decision == nil || capped.Decision.Source != "RULE" {
		t.Fatalf("points decision: %+v", capped)
	}
	call(resident, "GET", cappedURL, nil, 404, nil)
	var trace core.ReviewRun
	traceURL := fmt.Sprintf("/moderation/tasks/%d/runs", capped.ID)
	call(organizer, "GET", traceURL, nil, 403, nil)
	call(moderator, "GET", traceURL, nil, 200, &trace)
	var author core.Account
	call(organizer, "GET", "/me", nil, 200, &author)
	if trace.Author.Name != author.Name || trace.Author.Organization != author.Organization {
		t.Fatalf("unexpected task author: %+v", trace.Author)
	}
	if len(trace.Rules) != 6 || trace.Rules[2].Status != "FAIL" || trace.Rules[3].Status != "SKIPPED" ||
		trace.Rules[5].ID != "WORK_TYPES" || trace.Rules[5].Status != "PASS" ||
		len(trace.History) != 1 || trace.History[0].RuleID != "DEMO_POINTS_CAP" || trace.PolicyVersion != policy.Version {
		t.Fatalf("unexpected L0 trace: %+v", trace)
	}

	var rejected core.Task
	call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик", Title: "Объективный запрет", Description: "Проверка демонстрационной политики",
		Category: "Сбор персональных данных", WorkTypeIDs: []int64{901}, Location: "Казань", Points: 25, StartsAt: now.Add(-time.Hour).Unix(),
		EndsAt: now.Add(time.Hour).Unix(), Steps: []core.Step{{ID: "report", Type: "report"}}}, 200, &rejected)
	call(organizer, "POST", fmt.Sprintf("/tasks/%d/submit", rejected.ID), map[string]int64{"version_id": rejected.VersionID}, 200, &rejected)
	if rejected.Status != "REJECTED" || rejected.Decision == nil || rejected.Decision.Source != "RULE" {
		t.Fatalf("hard rejection: %+v", rejected)
	}
	publish := func(points int64, step core.Step) core.Task {
		t.Helper()
		var task core.Task
		call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик", Title: fmt.Sprintf("Городское задание %d", points), Description: "Описание", Category: "Городские инициативы", WorkTypeIDs: []int64{401},
			Location: "Казань", Points: points, StartsAt: now.Add(-time.Hour).Unix(), EndsAt: now.Add(time.Hour).Unix(),
			Steps: []core.Step{step}}, 200, &task)
		url := fmt.Sprintf("/tasks/%d", task.ID)
		call(resident, "GET", url, nil, 404, nil)
		call(organizer, "POST", url+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
		decision := fmt.Sprintf("/moderation/tasks/%d/decision", task.ID)
		call(organizer, "POST", decision, action{VersionID: task.VersionID, Action: "approve", Reason: "Проверено"}, 403, nil)
		call(moderator, "POST", decision, action{VersionID: task.VersionID + 1, Action: "approve", Reason: "Проверено"}, 409, nil)
		call(moderator, "POST", decision, action{VersionID: task.VersionID, Action: "approve", Reason: "Проверено"}, 200, nil)
		call(resident, "GET", url, nil, 200, nil)
		return task
	}
	report := publish(25, core.Step{ID: "report", Type: "report"})
	var duplicate core.Task
	duplicateInput := report.TaskInput
	duplicateInput.Title = "  ГОРОДСКОЕ   задание 25  "
	call(organizer, "POST", "/tasks", duplicateInput, 200, &duplicate)
	call(organizer, "POST", fmt.Sprintf("/tasks/%d/submit", duplicate.ID),
		map[string]int64{"version_id": duplicate.VersionID}, 200, &duplicate)
	if duplicate.Status != "CHANGES_REQUESTED" || duplicate.Decision == nil || duplicate.Decision.Source != "RULE" {
		t.Fatalf("duplicate decision: %+v", duplicate)
	}
	survey := publish(5, core.Step{ID: "survey", Type: "survey", Questions: []core.Question{
		{ID: "visit", Text: "Посетили?", Options: []core.Option{{ID: "yes", Text: "Да"}, {ID: "no", Text: "Нет"}}},
	}})
	enroll := func(task core.Task) string {
		t.Helper()
		var p core.Participation
		call(resident, "POST", fmt.Sprintf("/tasks/%d/participations", task.ID), nil, 200, &p)
		return fmt.Sprintf("/participations/%d", p.ID)
	}
	reportURL := enroll(report)
	call(resident, "POST", reportURL+"/report", map[string]string{"text": " "}, 400, nil)
	call(resident, "POST", reportURL+"/report", map[string]string{"text": "Был на субботнике"}, 200, nil)
	call(organizer, "POST", reportURL+"/review", action{Action: "return", Reason: "Укажите, что сделали"}, 200, nil)
	var latest []core.Participation
	call(resident, "GET", "/me/participations", nil, 200, &latest)
	if len(latest) != 1 || latest[0].ReviewReason != "Укажите, что сделали" {
		t.Fatalf("report history: %+v", latest)
	}
	call(resident, "POST", reportURL+"/report", map[string]string{"text": "Собрал мусор во дворе"}, 200, nil)
	// Race real requests against the same SQLite ledger row.
	var group sync.WaitGroup
	statuses := make(chan int, 2)
	for range 2 {
		group.Go(func() {
			status, _, err := request(organizer, srv.URL, "POST", reportURL+"/review", action{Action: "approve", Reason: "Проверено"})
			if err != nil {
				t.Error(err)
			}
			statuses <- status
		})
	}
	group.Wait()
	first, second := <-statuses, <-statuses
	if first > second {
		first, second = second, first
	}
	if first != http.StatusOK || second != http.StatusConflict {
		t.Fatalf("concurrent approvals: %d and %d", first, second)
	}
	call(resident, "POST", reportURL+"/report", map[string]string{"text": "Повтор"}, 409, nil)
	surveyURL := enroll(survey)
	call(resident, "POST", surveyURL+"/survey", map[string]any{"answers": map[string]string{}}, 400, nil)
	call(resident, "POST", surveyURL+"/survey", map[string]any{"answers": map[string]string{"visit": "yes"}}, 200, nil)
	call(resident, "POST", surveyURL+"/survey", map[string]any{"answers": map[string]string{"visit": "yes"}}, 409, nil)
	var balance map[string]int
	call(resident, "GET", "/me/points", nil, 200, &balance)
	if balance["balance"] != 30 {
		t.Fatalf("earned balance = %v", balance)
	}
	var original, replayed core.Redemption
	call(resident, "POST", "/rewards/1/redeem", map[string]string{"idempotency_key": "first"}, 200, &original)
	call(resident, "POST", "/rewards/1/redeem", map[string]string{"idempotency_key": "first"}, 200, &replayed)
	if original != replayed || original.Code == "" {
		t.Fatalf("redemptions = %+v and %+v", original, replayed)
	}
	call(resident, "POST", "/rewards/1/redeem", map[string]string{"idempotency_key": "second"}, 409, nil)
	if _, err := db.ExecContext(ctx, "INSERT INTO rewards(id,name,price) VALUES (2,'Недоступная награда',1)"); err != nil {
		t.Fatal(err)
	}
	call(resident, "POST", "/rewards/2/redeem", map[string]string{"idempotency_key": "empty-stock"}, 409, nil)
	var contribution core.Contribution
	call(organizer, "GET", "/me/contribution", nil, 403, nil)
	call(resident, "GET", "/me/contribution", nil, 200, &contribution)
	if contribution.Balance != 5 || contribution.Earned != 30 || contribution.Spent != 25 || contribution.XP != 30 ||
		contribution.Completed != 2 || contribution.Rewards != 1 || contribution.TimeSeconds != 0 ||
		len(contribution.Categories) != 1 || contribution.Categories[0].XP != 30 {
		t.Fatalf("contribution after redemption: %+v", contribution)
	}
	// Restart the app against the same database while retaining the browser cookie.
	srv.Close()
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	srv = httptest.NewServer(New(core.Store{DB: db, Now: clock, Policy: policy}, true))
	defer srv.Close()
	call(resident, "GET", "/me/points", nil, 200, &balance)
	if balance["balance"] != 5 {
		t.Fatalf("persisted balance = %v", balance)
	}
	var redemptions []core.Redemption
	call(resident, "GET", "/me/redemptions", nil, 200, &redemptions)
	if len(redemptions) != 1 || redemptions[0] != original {
		t.Fatalf("persisted redemptions = %+v", redemptions)
	}
}
