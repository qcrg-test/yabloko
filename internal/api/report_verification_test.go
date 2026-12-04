package api

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/reportverify"
)

type testReportReviewer struct {
	started chan reportverify.Snapshot
	release chan struct{}
	vision  bool
}

func (r testReportReviewer) SupportsReportImages() bool { return r.vision }
func (r testReportReviewer) ReviewReport(ctx context.Context, s reportverify.Snapshot) (reportverify.Result, error) {
	if r.started != nil {
		select {
		case r.started <- s:
		case <-ctx.Done():
			return reportverify.Result{}, ctx.Err()
		}
		select {
		case <-r.release:
		case <-ctx.Done():
			return reportverify.Result{}, ctx.Err()
		}
	}
	result := reportverify.Result{Model: "unit-test-reviewer"}
	for _, name := range s.Agents() {
		score := .99
		finding := reportverify.Finding{Agent: name, Status: "COMPLETE", Recommendation: "approve",
			Checked: []int{1}, Fulfilled: []int{1}, Score: &score, Summary: "Synthetic evidence for integration test",
			Evidence: []string{"report"}, Calls: []reportverify.Call{{Tool: "get_report", Evidence: "report"}}}
		if len(s.Objective) > 0 && s.Objective[0].State == "fail" {
			finding.Recommendation, finding.Fulfilled, finding.Unfulfilled = "reject", nil, []int{1}
		}
		result.Agents = append(result.Agents, finding)
	}
	if r.vision {
		score, sufficient := .99, true
		for _, photo := range s.Images {
			result.Photos = append(result.Photos, reportverify.PhotoFinding{AttachmentID: photo.ID, AnalysisStatus: "analyzed",
				Observed: "Тестовый результат обработки", Matched: []int{1}, Sufficient: &sufficient, Recommendation: "approve",
				Score: &score, Explanation: "Контролируемый результат для теста Go worker"})
		}
	}

	return result, nil
}

func (f *communityTest) createReportTask(organizer, moderator *http.Client, config *reportverify.Settings, steps ...core.Step) (path string, task core.Task) {
	f.t.Helper()
	now := f.store.Now().Unix()
	input := core.TaskInput{Title: "Тест уличной уборки", Description: "Соберите отходы и укажите цвет мешка.", Category: "Экология",
		WorkTypeIDs: []int64{101}, Customer: "Вымышленный центр", Location: "Вымышленный сквер",
		Points: 25, StartsAt: now - 60, EndsAt: now + 3600, Steps: steps, ReportVerification: config}
	if config != nil {
		bad := *config
		bad.Criteria = nil
		input.ReportVerification = &bad
		f.call(organizer, "POST", "/tasks", input, 400, nil)
		if slices.ContainsFunc(steps, func(step core.Step) bool { return step.PhotoRequired }) {
			bad.Criteria = []reportverify.Criterion{{Kind: "text", Text: "Проверка текста"}}
			f.call(organizer, "POST", "/tasks", input, 400, nil)
		}
		input.ReportVerification = config
	}
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	path = fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", path+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+path+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, nil)
	return
}

func (f *communityTest) waitForReportAudit(owner *http.Client, reportID int64, status string) core.ReportAudit {
	f.t.Helper()
	path := fmt.Sprintf("/organizer/reports/%d/verification", reportID)
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		var audit core.ReportAudit
		f.call(owner, "GET", path, nil, 200, &audit)
		if audit.Status == status {
			return audit
		}
		time.Sleep(25 * time.Millisecond)
	}
	f.t.Fatalf("report %d did not reach %s", reportID, status)
	return core.ReportAudit{}
}

func startReportWorker(t *testing.T, store core.Store, reviewer reportverify.Reviewer) {
	t.Helper()
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); store.RunReportWorker(ctx, reviewer) }()
	t.Cleanup(func() { stop(); <-done })
}

func TestReportVerificationWorkflow(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident, foreign := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident"), f.client(6, "organizer")
	config := reportverify.Settings{Enabled: true, Mode: "automatic", AllowReject: true,
		Criteria: []reportverify.Criterion{{Kind: "exact_text", Text: "Указан цвет", Value: "синий"}}}
	taskPath, task := f.createReportTask(organizer, moderator, &config, core.Step{ID: "report", Type: "report"},
		core.Step{ID: "survey", Type: "survey", Questions: []core.Question{{ID: "q", Text: "Участие завершено?",
			Options: []core.Option{{ID: "yes", Text: "Да"}, {ID: "no", Text: "Нет"}}}}})
	if task.ReportVerification.ApproveThreshold != .90 || task.ReportVerification.RejectThreshold != .95 {
		t.Fatalf("incorrect defaults: %+v", task.ReportVerification)
	}
	// Decode fresh to test omission rather than retaining fields from an earlier response.
	var public map[string]any
	f.call(resident, "GET", taskPath, nil, 200, &public)
	if _, ok := public["report_verification"]; ok {
		t.Fatal("resident received internal criteria")
	}
	var p core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &p)
	path := fmt.Sprintf("/participations/%d", p.ID)
	f.call(resident, "POST", path+"/report", map[string]string{"text": "Мы собрали отходы."}, 200, &p)
	first := p.ReportID
	reportPath := fmt.Sprintf("/organizer/reports/%d", first)
	auditPath := fmt.Sprintf("/organizer/reports/%d/verification", first)
	f.call(resident, "GET", "/organizer/reports", nil, 403, nil)
	f.call(resident, "GET", reportPath, nil, 403, nil)
	f.call(foreign, "GET", reportPath, nil, 404, nil)
	var cards []map[string]any
	f.call(organizer, "GET", "/organizer/reports", nil, 200, &cards)
	if len(cards) != 1 || cards[0]["report_verification_status"] != "QUEUED" || cards[0]["agent_recommendation"] != nil {
		t.Fatalf("queued report should have no agent recommendation: %v", cards)
	}
	for _, field := range []string{"agents", "attempts", "review_history", "attachment_ids", "settings"} {
		if _, ok := cards[0][field]; ok {
			t.Fatalf("report card leaked %s", field)
		}
	}
	f.call(resident, "GET", auditPath, nil, 403, nil)
	f.call(foreign, "GET", auditPath, nil, 404, nil)
	if _, err := f.store.DB.ExecContext(t.Context(), `UPDATE report_verification_jobs SET status='RUNNING',attempts=1,
		claim_token='stopped-worker',lease_until=? WHERE report_id=?`, f.store.Now().Unix()-1, first); err != nil {
		t.Fatal(err)
	}
	f.store.ReportPolicy = reportverify.Policy{AllowApprove: true, AllowReject: true}
	startReportWorker(t, f.store, testReportReviewer{})
	audit := f.waitForReportAudit(organizer, first, "DONE")
	if audit.Latest.Attempt != 2 || audit.Latest.Decision.Outcome != "REJECTED" || len(audit.Latest.Agents) != 2 {
		t.Fatalf("retry and rejection: %+v", audit)
	}
	var rejected core.OrganizerReport
	f.call(organizer, "GET", reportPath, nil, 200, &rejected)
	if rejected.ReviewResult != "REJECTED" || !rejected.AutomaticDecision || rejected.AgentRecommendation != "reject" {
		t.Fatalf("rejected report detail: %+v", rejected)
	}
	var items []map[string]any
	f.call(resident, "GET", "/me/participations", nil, 200, &items)
	if len(items) != 1 || items[0]["review_result"] != "REJECTED" || items[0]["status"] != "CHANGES_REQUESTED" {
		t.Fatalf("resident status: %v", items)
	}
	for _, field := range []string{"report_verification_status", "report_verification_reason", "review_history", "agent_recommendation", "automatic_decision"} {
		if _, ok := items[0][field]; ok {
			t.Fatalf("resident received %s", field)
		}
	}
	f.call(resident, "POST", path+"/report", map[string]string{"text": "Мы наполнили синий мешок."}, 200, &p)
	if p.ReportID == first {
		t.Fatal("resubmission reused the first report ID")
	}
	f.call(organizer, "GET", reportPath, nil, 404, nil)
	cards = nil
	f.call(organizer, "GET", "/organizer/reports", nil, 200, &cards)
	if len(cards) != 1 || cards[0]["report_id"] != float64(p.ReportID) || cards[0]["report_verification_outcome"] == "REJECTED" {
		t.Fatalf("the old report leaked into the current queue: %v", cards)
	}
	audit = f.waitForReportAudit(organizer, p.ReportID, "DONE")
	if audit.Latest.Decision.Outcome != "APPROVED" {
		t.Fatalf("unexpected corrected report result: %+v", audit)
	}
	f.call(organizer, "POST", path+"/review", map[string]any{"action": "approve", "report_id": p.ReportID}, 409, nil)
	var progress []core.Participation
	f.call(resident, "GET", "/me/participations", nil, 200, &progress)
	if len(progress) != 1 || progress[0].Status != "IN_PROGRESS" || progress[0].AwardedPoints != 0 {
		t.Fatalf("points credited before all steps: %+v", progress)
	}
	f.call(resident, "POST", path+"/survey", map[string]any{"answers": map[string]string{"q": "yes"}}, 200, nil)
	f.call(resident, "POST", path+"/survey", map[string]any{"answers": map[string]string{"q": "yes"}}, 409, nil)
	var reviewed core.OrganizerReport
	f.call(organizer, "GET", fmt.Sprintf("/organizer/reports/%d", p.ReportID), nil, 200, &reviewed)
	if reviewed.ReviewResult != "APPROVED" || !reviewed.AutomaticDecision || len(reviewed.Answers) != 1 ||
		reviewed.Answers[0].Answer != "Да" || len(reviewed.ReviewHistory) != 2 || reviewed.AwardedPoints != task.Points {
		t.Fatalf("incorrect enriched report detail: %+v", reviewed)
	}
	var owned []core.Participation
	f.call(organizer, "GET", "/organizer/participations", nil, 200, &owned)
	if len(owned) != 1 || owned[0].AwardedPoints != 25 || len(owned[0].ReviewHistory) != 2 ||
		!owned[0].ReviewHistory[0].Automatic || !owned[0].ReviewHistory[1].Automatic {
		t.Fatalf("expected one reward and two audit events: %+v", owned)
	}
	var inbox core.Inbox
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	var accepted, credited int
	for _, item := range inbox.Items {
		if item.Kind == "REPORT_APPROVED" && item.Title == "Отчёт принят автоматически" {
			accepted++
		}
		if item.Kind == "POINTS_EARNED" {
			credited++
		}
	}
	if accepted != 1 || credited != 1 {
		t.Fatalf("acceptance/credit notifications: %d/%d", accepted, credited)
	}
}

func TestReportWorkerDiscardsStaleResults(t *testing.T) {
	for _, revised := range []bool{false, true} {
		name := "manual decision"
		if revised {
			name = "new task revision"
		}
		t.Run(name, func(t *testing.T) {
			f := newCommunityTest(t)
			organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
			config := reportverify.Settings{Enabled: true, Mode: "automatic",
				Criteria: []reportverify.Criterion{{Kind: "exact_text", Text: "Цвет", Value: "синий"}}}
			path, task := f.createReportTask(organizer, moderator, &config, core.Step{ID: "report", Type: "report"})
			var p core.Participation
			f.call(resident, "POST", path+"/participations", nil, 200, &p)
			participationPath := fmt.Sprintf("/participations/%d", p.ID)
			body := "Синий мешок наполнен."
			f.call(resident, "POST", participationPath+"/report", map[string]string{"text": body}, 200, &p)
			reviewer := testReportReviewer{started: make(chan reportverify.Snapshot, 1), release: make(chan struct{})}
			f.store.ReportPolicy.AllowApprove = true
			startReportWorker(t, f.store, reviewer)
			select {
			case snapshot := <-reviewer.started:
				if snapshot.Body != body || snapshot.ReportID != p.ReportID || snapshot.Objective[0].State != "pass" {
					t.Fatalf("incorrect report evidence: %+v", snapshot)
				}
			case <-time.After(4 * time.Second):
				t.Fatal("worker never started")
			}
			wantStatus, wantReason := "CHANGES_REQUESTED", "Проверьте объём"
			if revised {
				wantStatus, wantReason = "PENDING_REVIEW", ""
				f.call(moderator, "PATCH", "/moderation"+path+"/event", core.EventUpdate{
					VersionID: task.VersionID, Description: task.Description, Location: "Другой вымышленный сквер",
					StartsAt: task.StartsAt, EndsAt: task.EndsAt,
				}, 200, nil)
			} else {
				f.call(organizer, "POST", participationPath+"/review", map[string]any{
					"action": "reject", "reason": wantReason, "report_id": p.ReportID,
				}, 200, nil)
			}
			close(reviewer.release)
			audit := f.waitForReportAudit(organizer, p.ReportID, "CANCELLED")
			for deadline := time.Now().Add(3 * time.Second); time.Now().Before(deadline); {
				f.call(organizer, "GET", fmt.Sprintf("/organizer/reports/%d/verification", p.ReportID), nil, 200, &audit)
				if len(audit.Attempts) > 0 {
					break
				}
				time.Sleep(25 * time.Millisecond)
			}
			if len(audit.Attempts) != 1 || audit.Attempts[0].Status != "CANCELLED" {
				t.Fatalf("missing audit for late result: %+v", audit)
			}
			var items []core.Participation
			f.call(resident, "GET", "/me/participations", nil, 200, &items)
			if len(items) != 1 || items[0].Status != wantStatus || items[0].AwardedPoints != 0 || items[0].ReviewReason != wantReason {
				t.Fatalf("automatic result overwrote current state: %+v", items)
			}
		})
	}
}

func TestReportVerificationWithoutModel(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
	config := reportverify.Settings{Enabled: true, Mode: "recommend",
		Criteria: []reportverify.Criterion{{Kind: "text", Text: "Указано, какая работа выполнена"}}}
	taskPath, _ := f.createReportTask(organizer, moderator, &config, core.Step{ID: "report", Type: "report"})
	var p core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &p)
	path := fmt.Sprintf("/participations/%d", p.ID)
	f.call(resident, "POST", path+"/report", map[string]string{"text": "Отходы собраны."}, 200, &p)
	startReportWorker(t, f.store, nil)
	audit := f.waitForReportAudit(organizer, p.ReportID, "FAILED")
	if len(audit.Latest.Agents) != 0 || audit.Latest.Decision.Outcome != "MANUAL" {
		t.Fatalf("invalid outage handling: %+v", audit)
	}
	f.call(organizer, "POST", path+"/review", map[string]any{"action": "approve", "report_id": p.ReportID}, 200, nil)
}

func TestReportRecommendationsAndVisualFallback(t *testing.T) {
	for _, mode := range []string{"recommend", "visual"} {
		t.Run(mode, func(t *testing.T) {
			f := newCommunityTest(t)
			organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
			config := reportverify.Settings{Enabled: true, Mode: "recommend",
				Criteria: []reportverify.Criterion{{Kind: "exact_text", Text: "Указан цвет", Value: "синий"}}}
			step := core.Step{ID: "report", Type: "report"}
			if mode == "visual" {
				config.Mode = "automatic"
				config.Criteria[0] = reportverify.Criterion{Kind: "visual", Text: "Показан чистый сквер"}
				step = core.Step{ID: "photo", Type: "photo", PhotoRequired: true, PhotoMin: 1, PhotoMax: 5}
			}
			path, _ := f.createReportTask(organizer, moderator, &config, step)
			var p core.Participation
			f.call(resident, "POST", path+"/participations", nil, 200, &p)
			path = fmt.Sprintf("/participations/%d", p.ID)
			if mode == "visual" {
				var file bytes.Buffer
				if err := png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 20, 20))); err != nil {
					t.Fatal(err)
				}
				var photo core.Attachment
				f.upload(resident, path+"/attachments", nil, "file", [][]byte{file.Bytes()}, 200, &photo)
				f.call(resident, "POST", path+"/evidence", map[string]any{"kind": "photo", "attachment_ids": []int64{photo.ID}}, 200, &p)
			} else {
				f.call(resident, "POST", path+"/report", map[string]string{"text": "Использовали синий мешок."}, 200, &p)
			}
			f.store.ReportPolicy.AllowApprove = true
			startReportWorker(t, f.store, testReportReviewer{})
			audit := f.waitForReportAudit(organizer, p.ReportID, "DONE")
			if audit.Latest.Decision.Outcome != "MANUAL" {
				t.Fatalf("unexpected automatic decision: %+v", audit)
			}
			if mode == "visual" && (!audit.Latest.VisualRequired || audit.Latest.Vision || !audit.Latest.AttachmentsValid || len(audit.Latest.Agents) != 2) {
				t.Fatalf("photo metadata incorrectly evaluated: %+v", audit.Latest)
			}
			var own []core.Participation
			f.call(resident, "GET", "/me/participations", nil, 200, &own)
			if len(own) != 1 || own[0].Status != "PENDING_REVIEW" || own[0].AwardedPoints != 0 {
				t.Fatalf("recommendation changed participation: %+v", own)
			}
		})
	}
}

func TestPhotoReportWorkerCommitsOnceAndFlagsDuplicate(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident, other := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident"), f.client(4, "resident")
	config := reportverify.Settings{Enabled: true, Mode: "automatic",
		Criteria: []reportverify.Criterion{{Kind: "visual", Text: "Результат виден"}}}
	path, _ := f.createReportTask(organizer, moderator, &config, core.Step{ID: "photo", Type: "photo", PhotoRequired: true, PhotoMin: 1, PhotoMax: 5})
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewRGBA(image.Rect(0, 0, 1800, 800))); err != nil {
		t.Fatal(err)
	}
	submit := func(client *http.Client, original []byte) (core.Participation, core.Attachment) {
		var p core.Participation
		f.call(client, "POST", path+"/participations", nil, 200, &p)
		report := fmt.Sprintf("/participations/%d", p.ID)
		f.call(client, "POST", report+"/evidence", map[string]any{"kind": "photo"}, 400, nil)
		var attachment core.Attachment
		f.upload(client, report+"/attachments", nil, "file", [][]byte{original}, 200, &attachment)
		f.call(client, "POST", report+"/evidence", map[string]any{"kind": "photo", "attachment_ids": []int64{attachment.ID}}, 200, &p)
		return p, attachment
	}
	initial, attachment := submit(resident, file.Bytes())
	f.store.ReportPolicy.AllowApprove = true
	startReportWorker(t, f.store, testReportReviewer{vision: true})
	audit := f.waitForReportAudit(organizer, initial.ReportID, "DONE")
	if audit.Latest.Decision.Outcome != "APPROVED" || !audit.Latest.Vision || len(audit.Latest.Photos) != 1 || audit.Latest.Photos[0].AttachmentID != attachment.ID {
		t.Fatalf("unexpected worker outcome: %+v", audit)
	}
	startReportWorker(t, f.store, testReportReviewer{vision: true})
	f.call(organizer, "POST", fmt.Sprintf("/participations/%d/review", initial.ID), map[string]any{"action": "approve", "report_id": initial.ReportID}, 409, nil)
	duplicate, _ := submit(other, file.Bytes())
	audit = f.waitForReportAudit(organizer, duplicate.ReportID, "DONE")
	if audit.Latest.Decision.Outcome != "MANUAL" || !audit.Latest.PhotoDuplicate {
		t.Fatalf("duplicate not held: %+v", audit)
	}
	var own []core.Participation
	f.call(resident, "GET", "/me/participations", nil, 200, &own)
	if len(own) != 1 || own[0].AwardedPoints != 25 || own[0].Status != "REWARDED" {
		t.Fatalf("invalid points or completion state: %+v", own)
	}
}

func TestPhotoReportWithTextAndCorruptStorage(t *testing.T) {
	f := newCommunityTest(t)
	organizer, moderator, resident := f.client(2, "organizer"), f.client(3, "moderator"), f.client(1, "resident")
	settings := &reportverify.Settings{Enabled: true, Mode: "automatic", Criteria: []reportverify.Criterion{
		{Kind: "exact_text", Text: "Назван цвет", Value: "чёрный"},
		{Kind: "visual", Text: "Виден мешок"},
	}}
	taskPath, task := f.createReportTask(organizer, moderator, settings, core.Step{ID: "report", Type: "report", PhotoRequired: true})
	if !task.Steps[0].PhotoRequired || task.ReportVerification.Criteria[1].Kind != "visual" {
		t.Fatalf("configuration was not persisted: %+v", task)
	}
	var p core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &p)
	path := fmt.Sprintf("/participations/%d", p.ID)
	f.call(resident, "POST", path+"/report", map[string]string{"text": "Чёрный мешок"}, 400, nil)
	var imageBytes bytes.Buffer
	if err := png.Encode(&imageBytes, image.NewRGBA(image.Rect(0, 0, 32, 32))); err != nil {
		t.Fatal(err)
	}
	var attachment core.Attachment
	f.upload(resident, path+"/attachments", nil, "file", [][]byte{imageBytes.Bytes()}, 200, &attachment)
	f.call(resident, "POST", path+"/report", map[string]any{"text": "Чёрный мешок", "attachment_ids": []int64{attachment.ID}}, 200, &p)
	var key string
	if err := f.store.DB.QueryRowContext(t.Context(), "SELECT storage_key FROM attachments WHERE id=?", attachment.ID).Scan(&key); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.store.UploadDir, key), []byte("damaged fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	f.store.ReportPolicy.AllowApprove = true
	startReportWorker(t, f.store, testReportReviewer{vision: true})
	audit := f.waitForReportAudit(organizer, p.ReportID, "DONE")
	if audit.Latest.Decision.Outcome != "MANUAL" || audit.Latest.AttachmentsValid || audit.Latest.Vision {
		t.Fatalf("damaged file reached visual approval: %+v", audit.Latest)
	}
}
