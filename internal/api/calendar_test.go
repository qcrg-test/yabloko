package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
)

func TestCalendarRangesAndReportDeadline(t *testing.T) {
	f := newCommunityTest(t)
	resident, organizer, moderator := f.client(1, "resident"), f.client(2, "organizer"), f.client(3, "moderator")
	other := f.client(4, "resident")
	zone := time.FixedZone("MSK", 3*60*60)
	day := f.store.Now().In(zone).AddDate(0, 0, 2)
	midnight := time.Date(day.Year(), day.Month(), day.Day(), 0, 0, 0, 0, zone).Unix()
	const hour = int64(3600)

	makeEvent := func(title, schedule string, start, end, due int64) (core.Task, string) {
		t.Helper()
		var task core.Task
		f.call(organizer, "POST", "/tasks", core.TaskInput{Customer: "Тестовый заказчик", Title: title, Description: "Задание для жителей района",
			Category: "Экология", WorkTypeIDs: []int64{101}, Points: 25, Location: "Сквер", StartsAt: start, EndsAt: end, Schedule: schedule, ReportDueAt: due,
			Steps: []core.Step{{ID: "report", Type: "report"}}}, 200, &task)
		path := fmt.Sprintf("/tasks/%d", task.ID)
		f.call(organizer, "POST", path+"/submit", map[string]int64{"version_id": task.VersionID}, 200, nil)
		f.call(moderator, "POST", "/moderation"+path+"/decision", action{VersionID: task.VersionID, Action: "approve"}, 200, &task)
		return task, path
	}
	timed, timedPath := makeEvent("Уборка вечерней смены", "timed", midnight-hour, midnight+hour, midnight+4*hour)
	allDay, allDayPath := makeEvent("Два дня сбора вещей", "all_day", midnight, midnight+48*hour, 0)
	untimed, _ := makeEvent("Гибкий график участия", "untimed", midnight+24*hour, midnight+48*hour, 0)
	makeEvent("Заканчивается ровно в полночь", "timed", midnight-hour, midnight, 0)
	makeEvent("Начинается после окна", "timed", midnight+3*hour, midnight+5*hour, 0)

	invalid := allDay.TaskInput
	invalid.StartsAt++
	f.call(organizer, "POST", "/tasks", invalid, 400, nil)
	invalid = timed.TaskInput
	invalid.EndsAt = invalid.StartsAt
	f.call(organizer, "POST", "/tasks", invalid, 400, nil)
	invalid = timed.TaskInput
	invalid.ReportDueAt = invalid.EndsAt - 1
	f.call(organizer, "POST", "/tasks", invalid, 400, nil)

	var first, second core.Participation
	f.call(resident, "POST", timedPath+"/participations", nil, 200, &first)
	f.call(other, "POST", timedPath+"/participations", nil, 200, &second)
	f.call(resident, "POST", allDayPath+"/participations", nil, 200, nil)
	f.call(moderator, "POST", "/moderation"+allDayPath+"/cancel", action{VersionID: allDay.VersionID, Reason: "Закрыта площадка"}, 200, nil)

	rangePath := fmt.Sprintf("/me/calendar?from=%d&to=%d", midnight, midnight+3*hour)
	var events []core.CalendarEvent
	f.call(resident, "GET", rangePath+"&scope=all", nil, 200, &events)
	if len(events) != 1 || events[0].ID != timed.ID || events[0].EndsAt != midnight+hour || events[0].Schedule != "timed" {
		t.Fatalf("public half-open range: %+v", events)
	}
	f.call(resident, "GET", rangePath+"&scope=mine", nil, 200, &events)
	if len(events) != 2 || events[1].ID != allDay.ID || events[1].Status != "CANCELLED" || events[1].Available || events[1].Schedule != "all_day" {
		t.Fatalf("personal cancellation: %+v", events)
	}
	f.call(other, "GET", rangePath+"&scope=mine", nil, 200, &events)
	if len(events) != 1 || events[0].ID != timed.ID {
		t.Fatalf("another resident's calendar: %+v", events)
	}
	f.call(resident, "GET", fmt.Sprintf("/me/calendar?from=%d&to=%d&scope=all", midnight+25*hour, midnight+26*hour), nil, 200, &events)
	if len(events) != 1 || events[0].ID != untimed.ID || events[0].Schedule != "untimed" {
		t.Fatalf("untimed result: %+v", events)
	}
	for _, query := range []string{"from=1", "from=8&to=7", "from=1&to=99999999", "scope=invalid"} {
		f.call(resident, "GET", "/me/calendar?"+query, nil, 400, nil)
	}
	f.call(organizer, "GET", rangePath, nil, 403, nil)

	f.clock.Store(midnight + 2*hour)
	if _, err := f.store.DB.ExecContext(t.Context(), "UPDATE sessions SET expires_at=?", midnight+12*hour); err != nil {
		t.Fatal(err)
	}
	report := map[string]string{"text": "Уборка выполнена"}
	complete := map[string]int64{"version_id": timed.VersionID}
	completePath := "/organizer" + timedPath + "/complete"
	f.call(organizer, "POST", completePath, complete, 409, nil)
	late := f.client(5, "resident")
	f.call(late, "POST", timedPath+"/participations", nil, 409, nil)
	f.call(resident, "POST", fmt.Sprintf("/participations/%d/report", first.ID), report, 200, &first)
	if first.Status != "PENDING_REVIEW" {
		t.Fatalf("report after the event: %+v", first)
	}
	f.call(other, "GET", rangePath+"&scope=all", nil, 200, &events)
	if len(events) != 0 {
		t.Fatalf("report deadline extended public availability: %+v", events)
	}
	f.clock.Store(midnight + 4*hour)
	f.call(other, "POST", fmt.Sprintf("/participations/%d/report", second.ID), report, 409, nil)
	f.call(organizer, "POST", completePath, complete, 409, nil)
	f.call(organizer, "POST", fmt.Sprintf("/participations/%d/review", first.ID), action{Action: "approve", Reason: "Проверено"}, 200, nil)
	f.call(organizer, "POST", completePath, complete, 200, nil)
}
