package core

import (
	"context"
	"fmt"
	"strings"
)

type CalendarEvent struct {
	ID            int64  `json:"id"`
	Title         string `json:"title"`
	Category      string `json:"category"`
	Location      string `json:"location"`
	Points        int64  `json:"points"`
	StartsAt      int64  `json:"starts_at"`
	EndsAt        int64  `json:"ends_at"`
	Status        string `json:"status"`
	Available     bool   `json:"available"`
	Participation string `json:"participation,omitempty"`
}

const publiclyAvailable = `t.status='PUBLISHED' AND v.ends_at>? AND NOT EXISTS
	(SELECT 1 FROM json_each(v.verification_json) WHERE json_extract(value,'$.type') IN ('code','attendance'))`

func (s Store) Calendar(ctx context.Context, resident int64) ([]CalendarEvent, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id,v.title,v.category,v.location,v.points,v.starts_at,v.ends_at,t.status,COALESCE(p.status,''),(`+publiclyAvailable+`)
		FROM tasks t JOIN task_versions v ON v.id=t.current_version_id
		LEFT JOIN participations p ON p.task_id=t.id AND p.resident_id=?
		WHERE (`+publiclyAvailable+`) OR p.id IS NOT NULL ORDER BY v.starts_at,t.id`, s.Now().Unix(), resident, s.Now().Unix())
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (event CalendarEvent, err error) {
		err = row.Scan(&event.ID, &event.Title, &event.Category, &event.Location, &event.Points, &event.StartsAt, &event.EndsAt, &event.Status, &event.Participation, &event.Available)
		return event, err
	})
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
	if old.StartsAt != next.StartsAt || old.EndsAt != next.EndsAt {
		changes = append(changes, "дата или время")
	}
	if old.Location != next.Location {
		changes = append(changes, "место")
	}
	if old.Description != next.Description {
		changes = append(changes, "условия")
	}
	return fmt.Sprintf("В задании «%s» обновлены %s.", next.Title, strings.Join(changes, ", "))
}
