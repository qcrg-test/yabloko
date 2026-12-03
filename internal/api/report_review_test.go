package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/qcrg-test/yabloko/internal/core"
)

func TestReportCommentsAndExclusion(t *testing.T) {
	f := newCommunityTest(t)
	organizer, resident, other := f.client(2, "organizer"), f.client(1, "resident"), f.client(4, "resident")
	moderator, foreign := f.client(3, "moderator"), f.client(5, "organizer")
	now := f.store.Now().Unix()
	input := core.TaskInput{Customer: "Тестовый заказчик", Title: "Совместный субботник", Category: "Экология", WorkTypeIDs: []int64{101}, Description: "Сбор мусора", Location: "Парк", Points: 25,
		StartsAt: now - 60, EndsAt: now + 3600, Steps: []core.Step{{ID: "report", Type: "report"}}}
	var task core.Task
	f.call(organizer, "POST", "/tasks", input, 200, &task)
	taskPath := fmt.Sprintf("/tasks/%d", task.ID)
	f.call(organizer, "POST", taskPath+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
	f.call(moderator, "POST", "/moderation"+taskPath+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, nil)

	var first, second core.Participation
	f.call(resident, "POST", taskPath+"/participations", nil, 200, &first)
	f.call(other, "POST", taskPath+"/participations", nil, 200, &second)
	a, b := fmt.Sprintf("/participations/%d", first.ID), fmt.Sprintf("/participations/%d", second.ID)
	f.call(resident, "POST", a+"/report", map[string]string{"text": "Первая версия отчёта"}, 200, &first)
	f.call(other, "POST", b+"/report", map[string]string{"text": "Другой отчёт"}, 200, &second)
	old := first.ReportID
	f.call(foreign, "POST", a+"/exclude", nil, 404, nil)
	f.call(organizer, "POST", a+"/review", map[string]any{"action": "reject", "reason": "Укажите объём", "report_id": old}, 200, &first)
	if first.Status != "CHANGES_REQUESTED" {
		t.Fatalf("rejected report must be editable: %+v", first)
	}
	var own []map[string]any
	f.call(resident, "GET", "/me/participations", nil, 200, &own)
	if len(own) != 1 || own[0]["review_result"] != "REJECTED" || own[0]["review_reason"] != "Укажите объём" {
		t.Fatalf("resident result or last comment missing: %v", own)
	}
	if _, ok := own[0]["review_history"]; ok {
		t.Fatal("resident API returned report history")
	}
	first = core.Participation{}
	f.call(resident, "POST", a+"/report", map[string]string{"text": "Собрали три мешка"}, 200, &first)
	if first.ReviewResult != "" || len(first.ReviewHistory) != 0 {
		t.Fatalf("new submission retained a previous report decision or leaked history: %+v", first)
	}
	f.call(organizer, "POST", a+"/review", map[string]any{"action": "approve", "report_id": old}, 409, nil)
	current := first.ReportID
	first = core.Participation{}
	f.call(organizer, "POST", a+"/review", map[string]any{"action": "approve", "report_id": current}, 200, &first)
	if first.Status != "REWARDED" || len(first.ReviewHistory) != 2 || first.ReviewHistory[0].Comment != "" || first.ReviewHistory[1].Comment != "Укажите объём" {
		t.Fatalf("unexpected review history: %+v", first)
	}
	f.call(organizer, "POST", a+"/exclude", nil, 200, &first)
	f.call(organizer, "POST", a+"/exclude", nil, 200, nil)
	f.call(resident, "GET", "/me/participations", nil, 200, &own)
	if len(own) != 1 || own[0]["awarded_points"] != float64(25) {
		t.Fatalf("previously awarded points missing after exclusion: %v", own)
	}
	f.call(resident, "POST", a+"/report", map[string]string{"text": "Новая версия"}, 409, nil)
	f.call(organizer, "POST", b+"/exclude", nil, 200, &second)
	f.call(other, "POST", b+"/report", map[string]string{"text": "Новая версия"}, 409, nil)
	f.call(other, "POST", taskPath+"/participations", nil, 409, nil)
	var inbox core.Inbox
	f.call(other, "GET", "/me/notifications", nil, 200, &inbox)
	for _, item := range inbox.Items {
		if strings.Contains(item.Body, "Укажите объём") {
			t.Fatal("comment visible to a different resident")
		}
	}
	f.call(resident, "GET", "/me/notifications", nil, 200, &inbox)
	count := 0
	for _, item := range inbox.Items {
		if item.Kind == "PARTICIPANT_EXCLUDED" {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("duplicate exclusion notices: %d", count)
	}
	var points map[string]int
	f.call(resident, "GET", "/me/points", nil, 200, &points)
	if points["balance"] != 25 || first.Status != "EXCLUDED" || second.Status != "EXCLUDED" {
		t.Fatalf("exclusion modified earned points or failed to update status: %v", points)
	}
}
