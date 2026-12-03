package api

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
)

type communityTest struct {
	t     *testing.T
	store core.Store
	srv   *httptest.Server
	clock *atomic.Int64
	path  string
}

func newCommunityTest(t *testing.T) *communityTest {
	t.Helper()
	ctx := t.Context()
	dir := t.TempDir()
	path := filepath.Join(dir, "state.db")
	db, err := storage.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		t.Fatal(err)
	}
	secret, err := storage.Secret(ctx, db, "attendance")
	if err != nil {
		t.Fatal(err)
	}
	clock := new(atomic.Int64)
	clock.Store(time.Date(2026, 11, 30, 20, 59, 0, 0, time.UTC).Unix())
	store := core.Store{DB: db, Policy: policy, Now: func() time.Time { return time.Unix(clock.Load(), 0) },
		UploadDir: filepath.Join(dir, "images"), QRSecret: secret}
	srv := httptest.NewServer(New(store, true))
	t.Cleanup(srv.Close)
	return &communityTest{t, store, srv, clock, path}
}

func (f *communityTest) call(client *http.Client, method, path string, body any, status int, out any) {
	f.t.Helper()
	got, raw, err := request(client, f.srv.URL, method, path, body)
	if err != nil || got != status {
		f.t.Fatalf("%s %s => %d (%s), %v; want %d", method, path, got, raw, err, status)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			f.t.Fatal(err)
		}
	}
}

func (f *communityTest) client(id int64, role string) *http.Client {
	f.t.Helper()
	jar, err := cookiejar.New(nil)
	if err != nil {
		f.t.Fatal(err)
	}
	client := &http.Client{Jar: jar, Timeout: 5 * time.Second}
	if id <= 3 {
		f.call(client, "POST", "/session", map[string]int64{"user_id": id}, 200, nil)
		return client
	}
	ctx := context.Background()
	_, err = f.store.DB.ExecContext(ctx, "INSERT INTO users(id,name,role) VALUES (?,'Private name',?)", id, role)
	if err != nil {
		f.t.Fatal(err)
	}
	raw := fmt.Sprintf("%064x", id)
	hash := sha256.Sum256([]byte(raw))
	_, err = f.store.DB.ExecContext(ctx, "INSERT INTO sessions(token_hash,user_id,expires_at) VALUES (?,?,?)",
		hash[:], id, f.store.Now().Add(sessionAge).Unix())
	if err != nil {
		f.t.Fatal(err)
	}
	base, err := url.Parse(f.srv.URL)
	if err != nil {
		f.t.Fatal(err)
	}
	jar.SetCookies(base, []*http.Cookie{{Name: cookieName, Value: raw, Path: "/"}})
	return client
}

func (f *communityTest) publish(organizer, moderator *http.Client, title string, points int64, district string) (task core.Task) {
	f.t.Helper()
	now := f.store.Now()
	f.call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик", Title: title, Description: "Открытое городское задание",
		Category: "Экология", WorkTypeIDs: []int64{101}, District: district, Points: points, StartsAt: now.Add(-time.Hour).Unix(), EndsAt: now.Add(15 * time.Minute).Unix(),
		Location: "Казань", Steps: []core.Step{{ID: "survey", Type: "survey", Questions: []core.Question{
			{ID: "visit", Text: "Участвовали?", Options: []core.Option{{ID: "yes", Text: "Да"}, {ID: "no", Text: "Нет"}}},
		}}}}, 200, &task)
	f.call(organizer, "POST", fmt.Sprintf("/tasks/%d/submit", task.ID), map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", fmt.Sprintf("/moderation/tasks/%d/decision", task.ID),
		action{VersionID: task.VersionID, Action: "approve", Reason: "Проверено"}, 200, nil)
	return task
}

func (f *communityTest) earn(resident *http.Client, task core.Task) {
	f.t.Helper()
	var participation core.Participation
	f.call(resident, "POST", fmt.Sprintf("/tasks/%d/participations", task.ID), nil, 200, &participation)
	f.call(resident, "POST", fmt.Sprintf("/participations/%d/survey", participation.ID),
		map[string]any{"answers": map[string]string{"visit": "yes"}}, 200, nil)
}

func TestLeaderboard(t *testing.T) {
	f := newCommunityTest(t)
	resident, organizer, moderator := f.client(1, "resident"), f.client(2, "organizer"), f.client(3, "moderator")
	monthly := "/leaderboard?period=month"
	f.call(f.srv.Client(), "GET", monthly, nil, 401, nil)
	f.call(organizer, "GET", monthly, nil, 403, nil)
	f.call(moderator, "PUT", "/me/leaderboard", map[string]bool{"enabled": true}, 403, nil)
	f.call(resident, "GET", "/leaderboard?period=day", nil, 400, nil)
	f.call(resident, "PUT", "/me/leaderboard", map[string]bool{}, 400, nil)

	older := f.publish(organizer, moderator, "Вклад в ноябре", 25, "")
	f.earn(resident, older)
	f.call(resident, "POST", "/rewards/1/redeem", map[string]string{"idempotency_key": "reward"}, 200, nil)
	f.clock.Add(60)
	newer := f.publish(organizer, moderator, "Вклад в декабре", 10, "kirovsky")
	f.earn(resident, newer)

	var board core.Leaderboard
	f.call(resident, "GET", monthly, nil, 200, &board)
	if board.XP != 10 || board.Place == nil || *board.Place != 1 || board.Profile.Enabled || len(board.Entries) != 0 {
		t.Fatalf("private position and month boundary: %+v", board)
	}
	var contribution core.Contribution
	f.call(resident, "GET", "/me/contribution", nil, 200, &contribution)
	if contribution.XP != 35 || contribution.Level.Number != 2 || !contribution.Achievements[0].Earned ||
		contribution.Achievements[1].Earned || len(contribution.Months) != 6 ||
		contribution.Months[4] != (core.MonthlyContribution{Month: "2026-11", Completed: 1, XP: 25}) ||
		contribution.Months[5] != (core.MonthlyContribution{Month: "2026-12", Completed: 1, XP: 10}) {
		t.Fatalf("progression from confirmed monthly activity: %+v", contribution)
	}

	optIn := func(client *http.Client, enabled bool) (profile core.LeaderboardProfile) {
		f.call(client, "PUT", "/me/leaderboard", map[string]bool{"enabled": enabled}, 200, &profile)
		return profile
	}
	own := optIn(resident, true)
	if !own.Enabled || !strings.HasPrefix(own.Pseudonym, "Волонтёр ") {
		t.Fatalf("unexpected pseudonym: %+v", own)
	}
	var next core.LeaderboardProfile
	for id := int64(4); id <= 14; id++ {
		other := f.client(id, "resident")
		f.earn(other, newer)
		profile := optIn(other, true)
		if id == 4 {
			next = profile
		}
	}
	f.call(resident, "GET", monthly, nil, 200, &board)
	if len(board.Entries) != 10 || board.Entries[0].Pseudonym != own.Pseudonym || board.Entries[1].Pseudonym != next.Pseudonym ||
		board.Entries[9].Position != 10 || board.Entries[9].XP != 10 {
		t.Fatalf("top 10 and deterministic ties: %+v", board)
	}
	f.call(resident, "GET", "/leaderboard?period=all", nil, 200, &board)
	if board.XP != 35 || board.Entries[0].XP != 35 {
		t.Fatalf("redemption reduced XP: %+v", board)
	}
	var districts []core.DistrictContribution
	f.call(resident, "GET", "/districts", nil, 200, &districts)
	if len(districts) != 7 || districts[0].Code != "kirovsky" ||
		districts[0].XP != 120 || districts[0].Participants != 12 || districts[0].Completed != 12 || districts[1].XP != 0 {
		t.Fatalf("district totals only consider tagged credited tasks: %+v", districts)
	}
	badDistrict := newer.TaskInput
	badDistrict.District = "unknown"
	f.call(organizer, "POST", "/tasks", badDistrict, 400, nil)

	optIn(resident, false)
	board = core.Leaderboard{}
	f.call(resident, "GET", monthly, nil, 200, &board)
	if board.Profile.Enabled || board.Profile.Pseudonym != "" || board.Place == nil || *board.Place != 1 ||
		len(board.Entries) != 10 || board.Entries[0].Pseudonym != next.Pseudonym {
		t.Fatalf("opt-out or private position: %+v", board)
	}
	if restored := optIn(resident, true); restored != own {
		t.Fatalf("pseudonym changed after rejoining: %+v", restored)
	}
}
