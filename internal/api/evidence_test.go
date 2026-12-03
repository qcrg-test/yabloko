package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestMixedVerification(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	db, err := storage.Open(ctx, filepath.Join(dir, "mixed.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "INSERT INTO users(id,name,role) VALUES (4,'Другой житель','resident')"); err != nil {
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
	var clock atomic.Int64
	clock.Store(time.Now().Truncate(30 * time.Second).Unix())
	now := func() time.Time { return time.Unix(clock.Load(), 0) }
	store := core.Store{DB: db, Now: now, Policy: policy, QRSecret: secret, UploadDir: filepath.Join(dir, "uploads")}
	server := httptest.NewServer(New(store, true))
	defer server.Close()
	call := func(client *http.Client, method, path string, body any, code int, out any) {
		t.Helper()
		status, raw, err := request(client, server.URL, method, path, body)
		if err != nil || status != code {
			t.Fatalf("%s %s => %d (%s), %v; want %d", method, path, status, raw, err, code)
		}
		if out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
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
	resident, organizer, moderator := login(1), login(2), login(3)
	var task core.Task
	input := core.TaskInput{Customer: "Тестовый заказчик", Title: "Составное задание", Description: "Проверка всех шагов",
		Location: "Казань", Category: "Городские инициативы", WorkTypeIDs: []int64{401}, Points: 25, StartsAt: now().Add(-time.Hour).Unix(), EndsAt: now().Add(time.Hour).Unix(),
		Steps: []core.Step{
			{ID: "enter", Type: "code"},
			{ID: "photo", Type: "report", PhotoRequired: true},
			{ID: "survey", Type: "survey", Questions: []core.Question{{ID: "q", Text: "Выполнено?", Options: []core.Option{{ID: "yes", Text: "Да"}, {ID: "no", Text: "Нет"}}}}},
			{ID: "gate", Type: "attendance", MinimumSeconds: 60},
		}}
	legacySteps := input.Steps
	input.Steps = []core.Step{{ID: "report", Type: "report"}}
	call(organizer, "POST", "/tasks", input, 200, &task)
	rawSteps, err := json.Marshal(legacySteps)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, "UPDATE task_versions SET verification_json=? WHERE id=?", string(rawSteps), task.VersionID); err != nil {
		t.Fatal(err)
	}
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	organizerPath := "/organizer" + taskPath
	call(organizer, "POST", taskPath+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve", Reason: "Проверено"}, 200, nil)
	var p core.Participation
	call(resident, "POST", taskPath+"/participations", nil, 200, &p)
	other, err := store.Enroll(ctx, 4, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/participations/%d", p.ID)
	submitted := map[string]string{"text": "Убрал участок"}
	call(resident, "POST", path+"/report", submitted, 409, nil)
	var issued core.ParticipationToken
	call(organizer, "POST", organizerPath+"/codes", nil, 200, &issued)
	call(resident, "POST", path+"/code", evidenceToken{StepID: "enter", Code: issued.Token}, 200, &p)
	if _, err := store.ConsumeCode(ctx, 4, other.ID, "enter", issued.Token); err != core.ErrConflict {
		t.Fatalf("replayed code error: %v", err)
	}
	call(resident, "POST", path+"/report", submitted, 400, nil)
	upload := func(payload []byte, expected int) core.Attachment {
		t.Helper()
		var body bytes.Buffer
		writer := multipart.NewWriter(&body)
		part, err := writer.CreateFormFile("file", "image.png")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(payload); err != nil {
			t.Fatal(err)
		}
		if err := writer.Close(); err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest(http.MethodPost, server.URL+"/api/v1"+path+"/attachments", &body)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", writer.FormDataContentType())
		response, err := resident.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var attachment core.Attachment
		raw, err := io.ReadAll(response.Body)
		if err != nil || response.StatusCode != expected {
			t.Fatalf("upload status=%d body=%s err=%v", response.StatusCode, raw, err)
		}
		if expected == 200 {
			if err := json.Unmarshal(raw, &attachment); err != nil {
				t.Fatal(err)
			}
		}
		return attachment
	}
	upload([]byte("image/png disguise"), 400)
	var pixels bytes.Buffer
	if err := png.Encode(&pixels, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	photo := upload(pixels.Bytes(), 200)
	photoPath := fmt.Sprintf("/attachments/%d", photo.ID)
	call(organizer, "GET", photoPath, nil, 404, nil)
	call(resident, "POST", path+"/report", map[string]any{"text": "Убрал участок", "attachment_ids": []int64{photo.ID}}, 200, &p)
	if p.Status != "PENDING_REVIEW" || len(p.AttachmentIDs) != 1 {
		t.Fatalf("report: %+v", p)
	}
	call(organizer, "GET", photoPath, nil, 200, nil)
	call(moderator, "GET", photoPath, nil, 404, nil)
	call(organizer, "POST", path+"/review", action{Action: "approve", Reason: "Фото проверено"}, 200, &p)
	if p.Status != "IN_PROGRESS" {
		t.Fatalf("premature reward: %+v", p)
	}
	call(resident, "POST", path+"/survey", map[string]any{"answers": map[string]string{"q": "yes"}}, 200, &p)
	if p.Status != "IN_PROGRESS" {
		t.Fatalf("premature reward: %+v", p)
	}
	phase := func(phase, operation string) {
		t.Helper()
		call(organizer, "POST", organizerPath+"/attendance/phase", phaseChange{Phase: phase, Action: operation}, 200, nil)
	}
	qr := func() string {
		t.Helper()
		var qr qrResponse
		call(organizer, "GET", organizerPath+"/attendance/qr", nil, 200, &qr)
		if !strings.HasPrefix(qr.Image, "data:image/png;base64,") {
			t.Fatal("missing visual QR")
		}
		return qr.Token
	}
	phase("check_in", "open")
	expired := qr()
	clock.Add(31)
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: expired}, 409, nil)
	entrance := qr()
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: entrance + "A"}, 400, nil)
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: entrance}, 200, &p)
	if p.AttendancePhase != "check_in" {
		t.Fatalf("missing check-in state: %+v", p)
	}
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: entrance}, 409, nil)
	phase("check_in", "close")
	phase("check_out", "open")
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: entrance}, 409, nil)
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: qr()}, 409, nil)
	clock.Add(60)
	checkout := qr()
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: checkout}, 200, &p)
	if p.Status != "REWARDED" || len(p.CompletedSteps) != 4 {
		t.Fatalf("completion: %+v", p)
	}
	call(resident, "POST", path+"/attendance", evidenceToken{StepID: "gate", Token: checkout}, 409, nil)
	var points map[string]int
	call(resident, "GET", "/me/points", nil, 200, &points)
	if points["balance"] != 25 {
		t.Fatalf("points=%v", points)
	}
	var contribution core.Contribution
	call(resident, "GET", "/me/contribution", nil, 200, &contribution)
	if contribution.TimeSeconds != 60 || contribution.Completed != 1 || contribution.XP != 25 ||
		len(contribution.Categories) != 1 || contribution.Categories[0].TimeSeconds != 60 {
		t.Fatalf("confirmed attendance totals: %+v", contribution)
	}
	call(organizer, "POST", organizerPath+"/cancel", action{VersionID: task.VersionID, Reason: "Площадка закрылась"}, 200, nil)
	call(resident, "GET", taskPath, nil, 200, nil)
	call(resident, "GET", "/me/points", nil, 200, &points)
	if points["balance"] != 25 {
		t.Fatalf("cancellation reversed points: %v", points)
	}
}
