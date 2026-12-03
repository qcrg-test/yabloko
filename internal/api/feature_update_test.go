package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestPhotoAndManualEvidence(t *testing.T) {
	f := newCommunityTest(t)
	resident, organizer, moderator := f.client(1, "resident"), f.client(2, "organizer"), f.client(3, "moderator")
	other := f.client(4, "resident")
	now := f.store.Now()
	input := core.TaskInput{Customer: "Тестовый заказчик", Title: "Фото до и после уборки", Description: "Покажите результат", Category: "Экология", WorkTypeIDs: []int64{101},
		Location: "Казань", Points: 25, StartsAt: now.Add(-time.Hour).Unix(), EndsAt: now.Add(time.Hour).Unix()}
	for _, methods := range [][]core.Step{
		{{ID: "old", Type: "attendance", MinimumSeconds: 60}},
		{{ID: "old", Type: "code"}},
		{{ID: "photo", Type: "photo", PhotoMax: 6}},
		{{ID: "photo", Type: "photo", PhotoMin: 3, PhotoMax: 2, PhotoRequired: true}},
	} {
		input.Steps = methods
		f.call(organizer, "POST", "/tasks", input, 400, nil)
	}
	input.Steps = []core.Step{
		{ID: "photo", Type: "photo", PhotoMin: 2, PhotoMax: 2, PhotoRequired: true, PhotoRequirements: "Фото до и после"},
		{ID: "manual", Type: "manual"},
	}
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", taskPath+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, nil)
	var p core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &p)
	participation := fmt.Sprintf("/participations/%d", p.ID)
	submit := func(kind string, ids []int64, code int) {
		f.call(resident, "POST", participation+"/evidence", map[string]any{"kind": kind, "attachment_ids": ids}, code, &p)
	}
	f.call(resident, "POST", participation+"/evidence", map[string]string{"kind": "manual"}, 409, nil)
	var photo bytes.Buffer
	if err := png.Encode(&photo, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	f.upload(resident, participation+"/attachments", nil, "file", [][]byte{[]byte("<svg/>")}, 400, nil)
	oversize := make([]byte, core.MaxPhotoBytes+1)
	copy(oversize, photo.Bytes())
	f.upload(resident, participation+"/attachments", nil, "file", [][]byte{oversize}, 400, nil)
	upload := func() (a core.Attachment) {
		f.upload(resident, participation+"/attachments", nil, "file", [][]byte{photo.Bytes()}, 200, &a)
		return a
	}
	first, second, discard := upload(), upload(), upload()
	view := func(a core.Attachment) string { return fmt.Sprintf("/attachments/%d", a.ID) }
	f.call(other, "DELETE", view(discard), nil, 404, nil)
	f.call(resident, "DELETE", view(discard), nil, 200, nil)
	f.call(organizer, "GET", view(first), nil, 404, nil)
	for _, ids := range [][]int64{{first.ID}, {first.ID, first.ID}, {first.ID, second.ID, 888}, {first.ID, discard.ID}} {
		f.call(resident, "POST", participation+"/evidence", map[string]any{"kind": "photo", "attachment_ids": ids}, 400, nil)
	}
	submit("photo", []int64{first.ID, second.ID}, 200)
	if p.Status != "PENDING_REVIEW" {
		t.Fatalf("photo credited without review: %+v", p)
	}
	f.call(organizer, "GET", view(first), nil, 200, nil)
	f.call(resident, "DELETE", view(first), nil, 404, nil)
	f.call(organizer, "POST", participation+"/review", action{Action: "return", Reason: "Добавьте фото результата"}, 200, nil)
	submit("photo", []int64{first.ID, second.ID}, 200)
	f.call(organizer, "POST", participation+"/review", action{Action: "approve", Reason: "Проверено"}, 200, &p)
	if p.Status != "IN_PROGRESS" || len(p.CompletedSteps) != 1 {
		t.Fatalf("photo step ordering: %+v", p)
	}
	submit("manual", nil, 200)
	f.call(organizer, "POST", participation+"/review", action{Action: "approve", Reason: "Подтверждаю"}, 200, &p)
	if p.Status != "REWARDED" || len(p.CompletedSteps) != 2 {
		t.Fatalf("manual step ordering: %+v", p)
	}
	f.call(organizer, "POST", participation+"/review", action{Action: "approve", Reason: "Повтор"}, 409, nil)
	var points map[string]int
	f.call(resident, "GET", "/me/points", nil, 200, &points)
	if points["balance"] != 25 {
		t.Fatalf("balance=%v", points)
	}
	f.call(resident, "POST", "/rewards/1/redeem", map[string]string{"idempotency_key": "photo-reward"}, 200, nil)
	var history core.PointHistory
	f.call(organizer, "GET", "/me/points/history", nil, 403, nil)
	f.call(other, "GET", "/me/points/history", nil, 200, &history)
	if len(history.Items) != 0 {
		t.Fatalf("other resident history: %+v", history)
	}
	f.call(resident, "GET", "/me/points/history", nil, 200, &history)
	if len(history.Items) != 2 || history.Items[0].Delta != -25 || history.Items[0].Title != "Билет на городскую экскурсию" ||
		history.Items[1].TaskID != task.ID || history.Items[1].Delta != 25 || history.Items[1].Title != task.Title {
		t.Fatalf("resident ledger: %+v", history)
	}
	f.call(resident, "GET", "/me/points/history?before=0", nil, 400, nil)
	f.call(resident, "GET", fmt.Sprintf("/me/points/history?before=%d", history.Items[0].ID), nil, 200, &history)
	if len(history.Items) != 1 || history.Items[0].Delta != 25 {
		t.Fatalf("ledger cursor: %+v", history)
	}

	var reports []core.Participation
	f.call(resident, "GET", "/organizer/participations", nil, 403, nil)
	f.call(f.client(5, "organizer"), "GET", "/organizer/participations", nil, 200, &reports)
	if len(reports) != 0 {
		t.Fatalf("other organizer report list: %+v", reports)
	}
	f.call(organizer, "GET", "/organizer/participations", nil, 200, &reports)
	if len(reports) != 1 || reports[0].TaskTitle != task.Title || reports[0].ResidentName == "" || reports[0].ReportAt == 0 {
		t.Fatalf("organizer report list: %+v", reports)
	}

	var inbox core.Inbox
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	kinds := map[string]int{}
	for _, item := range inbox.Items {
		kinds[item.Kind]++
	}
	if kinds["REPORT_RETURNED"] != 1 || kinds["REPORT_APPROVED"] != 2 || kinds["POINTS_EARNED"] != 1 {
		t.Fatalf("notice types: %v", kinds)
	}
}

func TestCalendarNotificationsAndDemoSeed(t *testing.T) {
	f := newCommunityTest(t)
	resident, organizer, moderator := f.client(1, "resident"), f.client(2, "organizer"), f.client(3, "moderator")
	other := f.client(4, "resident")
	now := f.store.Now()
	input := core.TaskInput{Customer: "Тестовый заказчик", Title: "Волонтёрская встреча", Description: "Обсудить план уборки", Category: "Экология", WorkTypeIDs: []int64{101}, Location: "Сквер",
		Points: 25, StartsAt: now.Add(25 * time.Hour).Unix(), EndsAt: now.Add(26 * time.Hour).Unix(), Steps: []core.Step{{ID: "report", Type: "report"}}}
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", taskPath+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve", Reason: " "}, 200, &task)
	if task.Decision == nil || task.Decision.Reason != "" {
		t.Fatalf("expected no moderator comment: %+v", task)
	}
	f.call(resident, "POST", taskPath+"/participations", nil, 200, nil)
	f.call(resident, "POST", taskPath+"/participations", nil, 200, nil)
	var events []core.CalendarEvent
	f.call(resident, "GET", "/me/calendar", nil, 200, &events)
	if len(events) != 1 || !events[0].Available || events[0].Participation != "IN_PROGRESS" {
		t.Fatalf("calendar: %+v", events)
	}

	for range 2 {
		if err := f.store.CreateReminders(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	var inbox core.Inbox
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	if len(inbox.Items) != 1 || inbox.Items[0].Kind != "ENROLLED" {
		t.Fatalf("before reminder: %+v", inbox)
	}
	f.clock.Add(3600)
	for range 2 {
		if err := f.store.CreateReminders(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	if inbox.Unread != 2 || inbox.Items[0].Kind != "REMINDER" {
		t.Fatalf("reminder: %+v", inbox)
	}
	readPath := fmt.Sprintf("/me/notifications/%d/read", inbox.Items[0].ID)
	f.call(other, "PUT", readPath, nil, 404, nil)
	var ownOrganizerInbox core.Inbox
	f.call(organizer, "GET", "/me/notifications", nil, 200, &ownOrganizerInbox)
	if len(ownOrganizerInbox.Items) != 1 || ownOrganizerInbox.Items[0].Kind != "APPLICATION_PUBLISHED" {
		t.Fatalf("organizer inbox: %+v", ownOrganizerInbox)
	}
	f.call(organizer, "PUT", readPath, nil, 404, nil)
	f.call(resident, "PUT", readPath, nil, 200, nil)
	f.call(resident, "PUT", readPath, nil, 200, nil)
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	if inbox.Unread != 1 {
		t.Fatalf("idempotent read: %+v", inbox)
	}

	event := core.EventUpdate{VersionID: task.VersionID, Description: "Уборка и разбор инвентаря", Location: "Парк", StartsAt: task.StartsAt + 3600, EndsAt: task.EndsAt + 3600}
	f.call(organizer, "PATCH", "/moderation"+taskPath+"/event", event, 403, nil)
	f.call(moderator, "PATCH", "/moderation"+taskPath+"/event", event, 200, &task)
	f.call(moderator, "PATCH", "/moderation"+taskPath+"/event", event, 409, nil)
	f.call(resident, "GET", "/me/calendar", nil, 200, &events)
	if events[0].Location != "Парк" || events[0].StartsAt != event.StartsAt {
		t.Fatalf("updated calendar: %+v", events)
	}
	f.call(moderator, "POST", "/moderation"+taskPath+"/cancel", action{VersionID: task.VersionID, Reason: "Площадка закрыта"}, 200, nil)
	f.call(resident, "GET", "/me/calendar", nil, 200, &events)
	if len(events) != 1 || events[0].Available || events[0].Status != "CANCELLED" {
		t.Fatalf("cancelled calendar: %+v", events)
	}
	f.call(other, "GET", "/me/calendar", nil, 200, &events)
	if len(events) != 0 {
		t.Fatalf("other resident calendar: %+v", events)
	}
	f.call(other, "GET", taskPath, nil, 404, nil)
	f.call(resident, "GET", taskPath, nil, 200, nil)
	f.call(resident, "PUT", "/me/notifications/read-all", nil, 200, nil)
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	if inbox.Unread != 0 || len(inbox.Items) != 4 || inbox.Items[0].Kind != "TASK_CANCELLED" || inbox.Items[1].Kind != "TASK_CHANGED" {
		t.Fatalf("historical notifications: %+v", inbox)
	}

	f.srv.Close()
	if err := f.store.DB.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := storage.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	f.store.DB = reopened
	f.srv = httptest.NewServer(New(f.store, true))
	defer f.srv.Close()
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	if inbox.Unread != 0 || len(inbox.Items) != 4 {
		t.Fatalf("inbox after restart: %+v", inbox)
	}

	dbFile := filepath.Join(t.TempDir(), "demo.db")
	db, err := storage.Open(t.Context(), dbFile)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(t.Context(), db); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := storage.SeedDemoCommunity(t.Context(), db, now); err != nil {
			t.Fatal(err)
		}
	}
	demoStore := f.store
	demoStore.DB = db
	router := New(demoStore, true)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/demo/accounts", nil))
	var accounts []core.Account
	if err := json.Unmarshal(rec.Body.Bytes(), &accounts); err != nil {
		t.Fatal(err)
	}
	roles := map[string]int{}
	for _, account := range accounts {
		roles[account.Role]++
	}
	if roles["resident"] != 10 || roles["organizer"] != 3 || roles["moderator"] != 2 {
		t.Fatalf("demo role counts: %v", roles)
	}
	if !strings.Contains(rec.Body.String(), "Айгуль") {
		t.Fatal("missing fictitious demo user")
	}
	for _, account := range accounts {
		if account.Role != "resident" || account.ID == 1 {
			continue
		}
		stats, err := demoStore.Contribution(t.Context(), account.ID)
		if err != nil || stats.XP == 0 || account.District == "" {
			t.Fatalf("demo profile %+v: %+v %v", account, stats, err)
		}
	}
}
