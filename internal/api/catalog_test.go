package api

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strings"
	"testing"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestTaskCustomerAcrossRevisions(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
	day := (f.store.Now().Unix()+10800)/86400*86400 - 10800
	input := core.TaskInput{Title: "Уборка по договорённости", Description: "Сбор мусора", Category: "Экология",
		WorkTypeIDs: []int64{101}, Location: "Казань", Points: 25, StartsAt: day, EndsAt: day + 86400,
		Schedule: "untimed", ExpectedMinutes: 90, Steps: []core.Step{{ID: "report", Type: "report"}}}
	input.Customer = strings.Repeat("я", 301)
	f.call(organizer, "POST", "/tasks", input, 400, nil)
	input.Customer = "  Вымышленный комитет  "
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	if task.Customer != "Вымышленный комитет" || task.ExpectedMinutes != 90 {
		t.Fatalf("unexpected draft: %+v", task)
	}
	previous := task.VersionID
	path := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", path+"/submit", map[string]int64{"version_id": previous}, 200, nil)
	f.call(moderator, "POST", "/moderation"+path+"/decision", action{VersionID: previous, Action: "reject"}, 200, nil)
	input.Customer = ""
	f.call(organizer, "PATCH", path, input, 400, nil)
	input.Customer = "Другая вымышленная организация"
	f.call(resident, "PATCH", path, input, 403, nil)
	f.call(organizer, "PATCH", path, input, 200, &task)
	if task.VersionID == previous || task.Status != "DRAFT" || task.Customer != input.Customer {
		t.Fatalf("expected a new draft: %+v", task)
	}
	f.call(organizer, "POST", path+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+path+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, nil)
	f.call(resident, "GET", path, nil, 200, &task)
	if task.Customer != input.Customer || task.OrganizerName == "" || task.OrganizerName == task.Customer || task.ExpectedMinutes != 90 {
		t.Fatalf("unexpected resident detail: %+v", task)
	}
	f.call(moderator, "PATCH", "/moderation"+path+"/event", core.EventUpdate{
		VersionID: task.VersionID, Description: task.Description, Location: "Другое место",
		StartsAt: task.StartsAt, EndsAt: task.EndsAt,
	}, 200, &task)
	if task.Customer != input.Customer || task.ExpectedMinutes != 90 {
		t.Fatalf("event edit lost customer or expected duration: %+v", task)
	}
	var oldCustomer string
	if err := f.store.DB.QueryRowContext(t.Context(), "SELECT customer FROM task_versions WHERE id=?", previous).Scan(&oldCustomer); err != nil || oldCustomer != "Вымышленный комитет" {
		t.Fatalf("previous customer=%q, err=%v", oldCustomer, err)
	}

	f.call(organizer, "POST", "/tasks", input, 200, &task)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE task_versions SET customer='' WHERE id=?", task.VersionID); err != nil {
		t.Fatal(err)
	}
	input.Customer = ""
	f.call(organizer, "PATCH", fmt.Sprintf("/tasks/%d", task.ID), input, 200, nil)
}

func TestOrganizerOrganizationAndTaskOwnership(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
	foreign := f.client(30, "organizer")
	ctx := t.Context()
	if _, err := f.store.DB.ExecContext(ctx, "UPDATE users SET organization_id=(SELECT organization_id FROM users WHERE id=2) WHERE id=30"); err != nil {
		t.Fatal(err)
	}
	var account core.Account
	f.call(organizer, "GET", "/me", nil, 200, &account)
	now := f.store.Now().Unix()
	input := core.TaskInput{Title: "Задание организации", Description: "Сбор мусора", Category: "Экология",
		WorkTypeIDs: []int64{101}, Location: "Казань", Points: 25, StartsAt: now - 60, EndsAt: now + 3600,
		Steps: []core.Step{{ID: "report", Type: "report"}}}
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	if account.Organization == "" || task.Customer != account.Organization || task.OrganizerPerson != account.Name {
		t.Fatalf("default customer or organizer mismatch: %+v", task)
	}
	path := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(foreign, "GET", "/organizer"+path, nil, 404, nil)
	f.call(foreign, "GET", "/organizer"+path+"/participations", nil, 404, nil)
	f.call(resident, "GET", "/organizer"+path, nil, 403, nil)
	f.call(organizer, "GET", "/moderation"+path+"/runs", nil, 403, nil)
	f.call(resident, "GET", "/moderation"+path+"/runs", nil, 403, nil)
	f.call(organizer, "POST", path+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+path+"/decision",
		action{VersionID: task.VersionID, Action: "approve", Reason: "Согласовано для района"}, 200, nil)
	var detail core.OrganizerTaskDetail
	f.call(organizer, "GET", "/organizer"+path, nil, 200, &detail)
	if len(detail.History) != 1 || detail.History[0].Reason != "Согласовано для района" {
		t.Fatalf("missing owner's decision history: %+v", detail.History)
	}
	if _, err := f.store.DB.ExecContext(ctx, "INSERT INTO organizations(name) VALUES ('Вымышленный городской центр')"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.DB.ExecContext(ctx, "UPDATE users SET organization_id=(SELECT id FROM organizations WHERE name='Вымышленный городской центр') WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	var published map[string]any
	f.call(resident, "GET", path, nil, 200, &published)
	if published["customer"] != account.Organization || published["organizer_organization"] != "Вымышленный городской центр" {
		t.Fatalf("organization change rewrote the customer or was ignored: %+v", published)
	}
	for _, field := range []string{"decision", "review_status", "review_stage", "similarity", "risk_verdict", "history"} {
		if _, ok := published[field]; ok {
			t.Errorf("resident got forbidden task field %s", field)
		}
	}
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	if task.Customer != "Вымышленный городской центр" {
		t.Fatalf("default customer did not follow current organization: %q", task.Customer)
	}
}

func TestCatalogCapacityAndVersionedWorkTypes(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
	a, b := f.client(4, "resident"), f.client(5, "resident")
	now := f.store.Now().Unix()
	input := core.TaskInput{Customer: "Тестовый заказчик", Title: "Уборка в Парке", Category: "Экология", Description: "Собираем мусор вдоль дорожек",
		Location: "Казань", District: "vakhitovsky", Points: 25, Capacity: 2, StartsAt: now - 60, EndsAt: now + 3600,
		Steps: []core.Step{{ID: "report", Type: "report"}}}
	f.call(organizer, "POST", "/tasks", input, 400, nil)
	for _, ids := range [][]int64{{201}, {101, 101}} {
		input.WorkTypeIDs = ids
		f.call(organizer, "POST", "/tasks", input, 400, nil)
	}
	input.WorkTypeIDs = []int64{101, 103}
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", taskPath+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, nil)
	var own core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &own)
	f.call(resident, "POST", taskPath+"/participations", nil, 200, nil)
	type attempt struct {
		client *http.Client
		status int
		err    error
	}
	results := make(chan attempt, 2)
	for _, client := range []*http.Client{a, b} {
		go func() {
			code, _, err := request(client, f.srv.URL, "POST", taskPath+"/participations", nil)
			results <- attempt{client: client, status: code, err: err}
		}()
	}
	var lost *http.Client
	var rejected, accepted int
	for range 2 {
		res := <-results
		if res.err != nil {
			t.Fatal(res.err)
		}
		switch res.status {
		case 200:
			accepted++
		case 409:
			rejected++
			lost = res.client
		default:
			t.Fatalf("unexpected enrollment status: %d", res.status)
		}
	}
	if rejected != 1 || accepted != 1 {
		t.Fatalf("oversold seats: accepted %d and rejected %d", accepted, rejected)
	}
	catalog := "/catalog?category=Экология&work_type=102&work_type=103&q=ПАРКЕ&min_points=25&max_points=25&district=vakhitovsky"
	var matches []core.Task
	f.call(resident, "GET", catalog, nil, 200, &matches)
	if len(matches) != 1 || matches[0].Occupied != 2 || *matches[0].Free != 0 || len(matches[0].WorkTypes) != 2 {
		t.Fatalf("catalog: %+v", matches)
	}
	f.call(resident, "GET", catalog+"&not_enrolled=true", nil, 200, &matches)
	if len(matches) != 0 {
		t.Fatal("own enrollment was included")
	}
	f.call(resident, "GET", catalog+"&only_free=true", nil, 200, &matches)
	if len(matches) != 0 {
		t.Fatal("full task was included")
	}
	var calendar []core.CalendarEvent
	f.call(resident, "GET", "/me/calendar?scope=mine&category=Экология&work_type=103", nil, 200, &calendar)
	if len(calendar) != 1 || calendar[0].Available || calendar[0].Occupied != 2 {
		t.Fatalf("calendar: %+v", calendar)
	}

	limit := int64(1)
	change := core.EventUpdate{VersionID: task.VersionID, Description: task.Description, Location: task.Location, StartsAt: task.StartsAt, EndsAt: task.EndsAt, Capacity: &limit}
	f.call(moderator, "PATCH", "/moderation"+taskPath+"/event", change, 409, nil)
	f.call(resident, "POST", fmt.Sprintf("/participations/%d/withdraw", own.ID), nil, 200, nil)
	f.call(lost, "GET", catalog+"&only_free=true", nil, 200, &matches)
	if len(matches) != 1 || *matches[0].Free != 1 {
		t.Fatalf("withdrawal did not release a place: %+v", matches)
	}
	f.call(lost, "POST", taskPath+"/participations", nil, 200, nil)
	limit = 4
	f.call(moderator, "PATCH", "/moderation"+taskPath+"/event", change, 200, &task)
	if task.Capacity != 4 || len(task.WorkTypes) != 2 || *task.Free != 2 {
		t.Fatalf("edited capacity: %+v", task)
	}
	reopened, err := storage.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	var saved int
	if err := reopened.QueryRowContext(t.Context(), "SELECT COUNT(*) FROM task_work_types WHERE version_id=?", task.VersionID).Scan(&saved); err != nil || saved != 2 {
		t.Fatalf("saved work types: %d, %v", saved, err)
	}
}

func TestDemoFeedSeedIsIdempotent(t *testing.T) {
	f := newCommunityTest(t)
	for range 2 {
		if err := storage.SeedDemo(t.Context(), f.store.DB); err != nil {
			t.Fatal(err)
		}
		if err := storage.SeedDemoCommunity(t.Context(), f.store.DB, f.store.Now()); err != nil {
			t.Fatal(err)
		}
		if err := f.store.SeedDemoImpact(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	}
	var organizers, assigned, organizations int
	if err := f.store.DB.QueryRowContext(t.Context(), `SELECT COUNT(*),COUNT(organization_id),(SELECT COUNT(*) FROM organizations)
		FROM users WHERE role='organizer'`).Scan(&organizers, &assigned, &organizations); err != nil {
		t.Fatal(err)
	}
	if organizers != 3 || assigned != organizers || organizations != organizers {
		t.Fatalf("unexpected demo organizations: organizers=%d assigned=%d organizations=%d", organizers, assigned, organizations)
	}
	var illustration bytes.Buffer
	if err := png.Encode(&illustration, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := f.store.AddDemoImpactPhoto(t.Context(), "Книжный обмен в библиотеке", bytes.NewReader(illustration.Bytes())); err != nil {
			t.Fatal(err)
		}
	}

	var feed core.ImpactPage
	f.call(f.client(1, "resident"), "GET", "/impact", nil, 200, &feed)
	if feed.Summary.Posts != 10 || feed.Summary.Participants != 9 {
		t.Fatalf("seed totals: %+v", feed.Summary)
	}
	if feed.Posts[0].Title != "Субботник в парке Горького" {
		t.Fatalf("feed must show the latest publication first: %+v", feed.Posts[0])
	}
	seen := map[string]bool{}
	var confirmations int64
	var photos int
	for _, post := range feed.Posts {
		if !post.Demo || post.Thanks < 2 || post.Participants < 3 || len(post.Metrics) != 1 {
			t.Fatalf("seed post: %+v", post)
		}
		seen[post.Organization] = true
		confirmations += post.Participants
		photos += len(post.PhotoIDs)
	}
	if len(seen) != 3 || confirmations != 51 || photos != 1 {
		t.Fatalf("organizers: %v", seen)
	}
}
