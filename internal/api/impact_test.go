package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
)

func TestImpactFeed(t *testing.T) {
	f := newCommunityTest(t)
	resident, organizer, moderator := f.client(1, "resident"), f.client(2, "organizer"), f.client(3, "moderator")
	otherResident, otherOrganizer := f.client(4, "resident"), f.client(5, "organizer")
	now := f.store.Now()
	var task core.Task
	inputTask := core.TaskInput{Customer: "Тестовый заказчик", Title: "Уборка двора", Description: "Соберите мусор во дворе.",
		Category: "Экология", WorkTypeIDs: []int64{101}, District: "kirovsky", Points: 25, StartsAt: now.Add(-time.Hour).Unix(), EndsAt: now.Add(15 * time.Minute).Unix(),
		Location: "Казань", Steps: []core.Step{{ID: "report", Type: "report"}}}
	f.call(organizer, "POST", "/tasks", inputTask, 200, &task)
	legacy := append(inputTask.Steps, core.Step{ID: "qr", Type: "attendance", MinimumSeconds: 60})
	rawSteps, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE task_versions SET verification_json=? WHERE id=?", string(rawSteps), task.VersionID); err != nil {
		t.Fatal(err)
	}
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	organizerPath := "/organizer" + taskPath
	complete := map[string]int64{"version_id": task.VersionID}
	f.call(organizer, "POST", taskPath+"/submit", complete, 200, nil)
	f.call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve", Reason: "Проверено"}, 200, nil)
	f.call(organizer, "POST", organizerPath+"/complete", complete, 409, nil)
	f.call(otherOrganizer, "POST", organizerPath+"/complete", complete, 404, nil)

	var file bytes.Buffer
	px := image.NewRGBA(image.Rect(0, 0, 16, 16))
	px.SetRGBA(0, 0, color.RGBA{R: 10, G: 130, B: 80, A: 255})
	if err := png.Encode(&file, px); err != nil {
		t.Fatal(err)
	}
	privateEvidence := "Частный отчёт с данными, недоступными в ленте"
	enroll := func(client *http.Client, withPhoto bool) (path string, attachmentID int64) {
		t.Helper()
		var p core.Participation
		f.call(client, "POST", taskPath+"/participations", nil, 200, &p)
		path = fmt.Sprintf("/participations/%d", p.ID)
		input := map[string]any{"text": privateEvidence}
		if withPhoto {
			var a core.Attachment
			f.upload(client, path+"/attachments", nil, "file", [][]byte{file.Bytes()}, 200, &a)
			attachmentID = a.ID
			input["attachment_ids"] = []int64{a.ID}
		}
		f.call(client, "POST", path+"/report", input, 200, nil)
		return path, attachmentID
	}
	participationPath, privateID := enroll(resident, true)
	pendingPath, _ := enroll(otherResident, false)
	f.call(organizer, "POST", participationPath+"/review", action{Action: "approve", Reason: "Проверено лично"}, 200, nil)

	phase := func(name, action string) {
		f.call(organizer, "POST", organizerPath+"/attendance/phase", phaseChange{Phase: name, Action: action}, 200, nil)
	}
	attendance := func() {
		var qr qrResponse
		f.call(organizer, "GET", organizerPath+"/attendance/qr", nil, 200, &qr)
		f.call(resident, "POST", participationPath+"/attendance", evidenceToken{StepID: "qr", Token: qr.Token}, 200, nil)
	}
	phase("check_in", "open")
	attendance()
	phase("check_in", "close")
	phase("check_out", "open")
	f.clock.Add(75)
	attendance()

	input := core.ImpactInput{VersionID: task.VersionID, Description: "Очистили общественный двор.",
		Gratitude: "Спасибо всем, кто помог!", Metrics: []core.ImpactMetric{{Label: "Собрано отходов", Value: 12.5, Unit: "кг"}}}
	route := organizerPath + "/impact"
	f.upload(organizer, route, input, "photos", nil, 409, nil)
	f.clock.Store(task.EndsAt)
	f.call(organizer, "POST", organizerPath+"/complete", complete, 409, nil)
	f.call(organizer, "POST", pendingPath+"/review", action{Action: "return", Reason: "Отчёт не подтверждён"}, 200, nil)
	f.call(organizer, "POST", organizerPath+"/complete", complete, 200, &task)
	if task.Status != "COMPLETED" || task.ImpactPublished || task.ResultPostID != 0 {
		t.Fatalf("completion: %+v", task)
	}
	var detail core.OrganizerTaskDetail
	f.call(organizer, "GET", organizerPath, nil, 200, &detail)
	if detail.ConfirmedParticipants != 1 || detail.Task.ImpactPublished {
		t.Fatalf("unexpected result form context: %+v", detail)
	}
	f.call(organizer, "GET", organizerPath+"/attendance/qr", nil, 409, nil)
	f.upload(resident, route, input, "photos", nil, 403, nil)
	f.upload(otherOrganizer, route, input, "photos", nil, 404, nil)
	f.upload(organizer, route, input, "photos", [][]byte{file.Bytes(), []byte("corrupt")}, 400, nil)
	files, err := os.ReadDir(f.store.UploadDir)
	if err != nil || len(files) != 1 {
		t.Fatalf("failed multipart publication left extra photo files: %v, %v", files, err)
	}

	var post core.ImpactPost
	f.upload(organizer, route, input, "photos", [][]byte{file.Bytes()}, 200, &post)
	f.upload(organizer, route, input, "photos", nil, 409, nil)
	if post.Participants != 1 || post.TimeSeconds != 75 || len(post.PhotoIDs) != 1 || post.Metrics[0].Value != 12.5 || post.Thanks != 0 {
		t.Fatalf("published result: %+v", post)
	}
	f.call(organizer, "GET", organizerPath, nil, 200, &detail)
	if !detail.Task.ImpactPublished || detail.Task.Status != "COMPLETED" ||
		detail.Task.ResultPostID != post.ID || detail.Task.ResultsPublishedAt != post.CreatedAt {
		t.Fatalf("publication state differs from stored result: %+v", detail.Task)
	}
	f.call(resident, "GET", taskPath, nil, 200, &task)
	if !task.ImpactPublished || task.ResultPostID != post.ID {
		t.Fatalf("resident task missing publication: %+v", task)
	}
	var calendar []core.CalendarEvent
	f.call(resident, "GET", "/me/calendar?scope=mine", nil, 200, &calendar)
	if len(calendar) != 1 || !calendar[0].ImpactPublished || calendar[0].Status != "COMPLETED" {
		t.Fatalf("resident calendar missing publication: %+v", calendar)
	}
	postPath := fmt.Sprintf("/impact/%d", post.ID)
	var opened core.ImpactPost
	f.call(f.srv.Client(), "GET", postPath, nil, 401, nil)
	f.call(otherResident, "GET", postPath, nil, 200, &opened)
	f.call(otherResident, "GET", "/impact/99999", nil, 404, nil)
	if opened.ID != post.ID || opened.Description != input.Description || len(opened.PhotoIDs) != 1 {
		t.Fatalf("unexpected directly opened result: %+v", opened)
	}
	f.call(f.srv.Client(), "GET", "/impact", nil, 401, nil)
	f.call(resident, "GET", "/impact?before=0", nil, 400, nil)
	status, feed, err := request(otherResident, f.srv.URL, "GET", "/impact", nil)
	if err != nil || status != 200 || strings.Contains(string(feed), privateEvidence) || strings.Contains(string(feed), "attachment_ids") {
		t.Fatalf("unexpected public result: %d %s %v", status, feed, err)
	}
	f.call(otherResident, "GET", fmt.Sprintf("/attachments/%d", privateID), nil, 404, nil)
	photoPath := fmt.Sprintf("/impact/photos/%d", post.PhotoIDs[0])
	f.call(f.srv.Client(), "GET", photoPath, nil, 401, nil)
	rawStatus, rawPhoto, err := request(otherResident, f.srv.URL, "GET", photoPath, nil)
	if err != nil || rawStatus != 200 {
		t.Fatalf("public result photo: %d %v", rawStatus, err)
	}
	if _, err := png.Decode(bytes.NewReader(rawPhoto)); err != nil {
		t.Fatalf("invalid result image: %v", err)
	}

	thanks := fmt.Sprintf("/impact/%d/thanks", post.ID)
	var wait sync.WaitGroup
	for range 6 {
		wait.Go(func() {
			status, body, err := request(resident, f.srv.URL, "PUT", thanks, nil)
			if err != nil || status != 200 {
				t.Errorf("repeat reaction: %d %s %v", status, body, err)
			}
		})
	}
	wait.Wait()
	var reaction core.ImpactReaction
	f.call(otherResident, "PUT", thanks, nil, 200, &reaction)
	if reaction.Thanks != 2 || !reaction.Thanked {
		t.Fatalf("one reaction per user: %+v", reaction)
	}
	for range 2 {
		f.call(resident, "DELETE", thanks, nil, 200, &reaction)
		if reaction.Thanks != 1 || reaction.Thanked {
			t.Fatalf("idempotent cancellation: %+v", reaction)
		}
	}
	var following core.ImpactPage
	f.call(otherResident, "GET", "/impact", nil, 200, &following)
	if len(following.Posts) != 1 || !following.Posts[0].Thanked || following.Posts[0].Thanks != 1 {
		t.Fatalf("stored thanks state: %+v", following)
	}
	if following.Summary.Posts != 1 || following.Summary.Participants != 1 || following.Summary.TimeSeconds != 75 ||
		len(following.Categories) != 1 || following.Categories[0] != "Экология" {
		t.Fatalf("impact summary: %+v", following)
	}
	f.call(resident, "GET", "/impact?district=kirovsky", nil, 200, &following)
	if len(following.Posts) != 1 || following.Posts[0].District != "Кировский" {
		t.Fatalf("district filter: %+v", following)
	}
	f.call(resident, "GET", "/impact?district=sovetsky", nil, 200, &following)
	if len(following.Posts) != 0 || following.Summary.Posts != 0 {
		t.Fatalf("empty district filter: %+v", following)
	}
	f.call(resident, "PUT", "/impact/12345/thanks", nil, 404, nil)
}

func (f *communityTest) upload(client *http.Client, path string, metadata any, fileField string, files [][]byte, want int, out any) {
	f.t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	if metadata != nil {
		raw, err := json.Marshal(metadata)
		if err != nil {
			f.t.Fatal(err)
		}
		if err := writer.WriteField("result", string(raw)); err != nil {
			f.t.Fatal(err)
		}
	}
	for _, data := range files {
		part, err := writer.CreateFormFile(fileField, "photo.png")
		if err != nil {
			f.t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			f.t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		f.t.Fatal(err)
	}
	req, err := http.NewRequest(http.MethodPost, f.srv.URL+"/api/v1"+path, &body)
	if err != nil {
		f.t.Fatal(err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	resp, err := client.Do(req)
	if err != nil {
		f.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil || resp.StatusCode != want {
		f.t.Fatalf("POST %s => %d (%s), %v; want %d", path, resp.StatusCode, raw, err, want)
	}
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			f.t.Fatal(err)
		}
	}
}
