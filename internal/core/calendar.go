package core

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
)

type CalendarEvent struct {
	ID              int64      `json:"id"`
	Title           string     `json:"title"`
	Category        string     `json:"category"`
	Location        string     `json:"location"`
	Points          int64      `json:"points"`
	StartsAt        int64      `json:"starts_at"`
	EndsAt          int64      `json:"ends_at"`
	Schedule        string     `json:"schedule"`
	Status          string     `json:"status"`
	Capacity        int64      `json:"capacity"`
	Occupied        int64      `json:"occupied"`
	WorkTypes       []WorkType `json:"work_types,omitempty"`
	Available       bool       `json:"available"`
	Participation   string     `json:"participation,omitempty"`
	ImpactPublished bool       `json:"impact_published,omitempty"`
}

const publiclyAvailable = `t.status='PUBLISHED' AND v.ends_at>? AND NOT EXISTS
	(SELECT 1 FROM json_each(v.verification_json) WHERE json_extract(value,'$.type') IN ('code','attendance'))`

type CalendarQuery struct {
	TaskFilters
	From, To int64
	Scope    string
}

func (s Store) Calendar(ctx context.Context, resident int64, filter CalendarQuery) ([]CalendarEvent, error) {
	now := s.Now().Unix()
	query := `SELECT t.id,v.title,v.category,v.location,v.points,v.starts_at,v.ends_at,v.schedule,t.status,
		COALESCE(x.kind,p.status,''),v.capacity,` + occupiedSeats + `,` + workTypeJSON + `,((` + publiclyAvailable + `) AND (v.capacity=0 OR ` + occupiedSeats + `<v.capacity)),
		EXISTS (SELECT 1 FROM impact_posts i WHERE i.task_id=t.id)
		FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
		LEFT JOIN participations p ON p.task_id=t.id AND p.resident_id=? LEFT JOIN participation_exits x ON x.participation_id=p.id WHERE `
	args := []any{now, resident}
	switch filter.Scope {
	case "all":
		query += "(" + publiclyAvailable + ")"
		args = append(args, now)
	case "mine":
		query += "p.id IS NOT NULL"
	case "":
		query += "((" + publiclyAvailable + ") OR p.id IS NOT NULL)"
		args = append(args, now)
	default:
		return nil, ErrInvalid
	}
	if filter.From != 0 || filter.To != 0 {
		if filter.From < 1 || filter.To <= filter.From || filter.To-filter.From > 62*86400 {
			return nil, ErrInvalid
		}
		query += " AND v.starts_at<? AND v.ends_at>?"
		args = append(args, filter.To, filter.From)
	}
	query, args = filter.TaskFilters.apply(query, args)
	rows, err := s.DB.QueryContext(ctx, query+" ORDER BY v.starts_at,t.id", args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (event CalendarEvent, err error) {
		var workJSON string
		err = row.Scan(&event.ID, &event.Title, &event.Category, &event.Location, &event.Points, &event.StartsAt,
			&event.EndsAt, &event.Schedule, &event.Status, &event.Participation, &event.Capacity, &event.Occupied, &workJSON, &event.Available, &event.ImpactPublished)
		if err == nil {
			err = json.Unmarshal([]byte(workJSON), &event.WorkTypes)
		}
		return event, err
	})
}

func validSchedule(start, end int64, schedule string, reportDue int64) bool {
	if start < 1 || end <= start || (reportDue != 0 && reportDue < end) {
		return false
	}
	switch schedule {
	case "timed":
		return true
	case "all_day", "untimed":
		// Kazan civil dates currently begin at 21:00 UTC on the preceding day.
		return start%86400 == 75600 && end%86400 == 75600
	default:
		return false
	}
}

func (s Store) ResidentTask(ctx context.Context, resident, id int64) (Task, error) {
	task, err := scanTask(s.DB.QueryRowContext(ctx, taskQuery+` WHERE t.id=? AND (t.status='PUBLISHED'
		OR EXISTS (SELECT 1 FROM participations p WHERE p.task_id=t.id AND p.resident_id=?))`, id, resident))
	if err != nil {
		return task, err
	}
	task.Decision, task.ReferenceTrusted = nil, false
	task.ReviewStatus, task.ReviewStage, task.RiskVerdict = "", "", ""
	task.Similarity = nil
	return task, nil
}

func taskChangeText(old, next Task) string {
	var changes []string
	if old.StartsAt != next.StartsAt || old.EndsAt != next.EndsAt || old.Schedule != next.Schedule {
		changes = append(changes, "дата или время")
	}
	if old.Location != next.Location {
		changes = append(changes, "место")
	}
	if old.Capacity != next.Capacity {
		changes = append(changes, "вместимость")
	}
	if old.ReportDueAt != next.ReportDueAt {
		changes = append(changes, "срок подтверждения")
	}
	if old.Description != next.Description {
		changes = append(changes, "условия")
	}
	return fmt.Sprintf("В задании «%s» обновлены %s.", next.Title, strings.Join(changes, ", "))
}
