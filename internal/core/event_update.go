package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"
)

type EventUpdate struct {
	VersionID   int64  `json:"version_id"`
	Description string `json:"description"`
	Location    string `json:"location"`
	StartsAt    int64  `json:"starts_at"`
	EndsAt      int64  `json:"ends_at"`
	Schedule    string `json:"schedule,omitempty"`
	Capacity    *int64 `json:"capacity,omitempty"`
	ReportDueAt *int64 `json:"report_due_at,omitempty"`
}

func (s Store) UpdatePublishedEvent(ctx context.Context, actor Account, id int64, input EventUpdate) (task Task, err error) {
	if actor.Role != "moderator" || !textValid(input.Description, 5000) || !textValid(input.Location, 300) ||
		input.StartsAt < 1 || input.EndsAt <= input.StartsAt {
		return task, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		current, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", id))
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if current.Status != "PUBLISHED" || current.VersionID != input.VersionID ||
			(current.Decision != nil && current.Decision.AuditPending) || current.EndsAt <= now || input.EndsAt <= now ||
			s.Policy.ProhibitedCategory(current.Category) || slices.ContainsFunc(current.Steps, func(step Step) bool {
			return step.Type == "code" || step.Type == "attendance"
		}) {
			return ErrConflict
		}
		task = current
		if input.Capacity != nil {
			task.Capacity = *input.Capacity
			if task.Capacity < 0 {
				return ErrInvalid
			}
			if task.Capacity > 0 && task.Capacity < current.Occupied {
				return ErrConflict
			}
			task.updateFree()
		}
		task.Description, task.Location = strings.TrimSpace(input.Description), strings.TrimSpace(input.Location)
		task.StartsAt, task.EndsAt = input.StartsAt, input.EndsAt
		if input.Schedule != "" {
			task.Schedule = input.Schedule
		}
		if task.Schedule != "untimed" {
			task.ExpectedMinutes = 0
		}
		if input.ReportDueAt != nil {
			task.ReportDueAt = *input.ReportDueAt
		}
		if !validSchedule(task.StartsAt, task.EndsAt, task.Schedule, task.ReportDueAt) {
			return ErrInvalid
		}
		if task.TaskInput.Description == current.Description && task.Location == current.Location &&
			task.StartsAt == current.StartsAt && task.EndsAt == current.EndsAt &&
			task.Schedule == current.Schedule && task.ReportDueAt == current.ReportDueAt && task.Capacity == current.Capacity {
			return nil
		}

		var organization string
		if err := tx.QueryRowContext(ctx, "SELECT "+OrganizationNameSQL+" FROM users u WHERE u.id=?", current.OrganizerID).Scan(&organization); err != nil {
			return err
		}
		if conflict, err := s.submissionDecision(ctx, tx, task, organization); err != nil {
			return err
		} else if conflict != nil {
			return ErrConflict
		}
		task.Revision++
		if err := tx.QueryRowContext(ctx, `INSERT INTO task_versions
			(task_id,revision,title,description,category,points,starts_at,ends_at,location,verification_json,district_code,schedule,report_due_at,capacity,customer,expected_minutes,report_verification_json)
			SELECT task_id,?,title,?,category,points,?,?,?,verification_json,district_code,?,NULLIF(?,0),?,customer,?,report_verification_json FROM task_versions WHERE id=?
			RETURNING id`, task.Revision, task.Description, task.StartsAt, task.EndsAt, task.Location, task.Schedule, task.ReportDueAt, task.Capacity, task.ExpectedMinutes, current.VersionID).
			Scan(&task.VersionID); err != nil {
			return err
		}
		if err := setWorkTypes(ctx, tx, task.VersionID, task.Category, task.WorkTypeIDs); err != nil {
			return err
		}
		evidence, err := json.Marshal(map[string]int64{"previous_version_id": current.VersionID})
		if err != nil {
			return err
		}
		const reason = "Модератор подтвердил изменение мероприятия"
		if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,evidence_json,policy_version,created_at)
			VALUES (?,?,'PUBLISHED','HUMAN',?,?,?,?)`, task.VersionID, actor.ID, reason, string(evidence), s.Policy.Version, now); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE tasks SET current_version_id=? WHERE id=?", task.VersionID, id); err != nil {
			return err
		}
		if err := s.taskNotifications(ctx, tx, id, "TASK_CHANGED", strconv.FormatInt(task.VersionID, 10),
			"Мероприятие изменилось", taskChangeText(current, task)); err != nil {
			return err
		}
		task.Decision = &Decision{Outcome: "PUBLISHED", Source: "HUMAN", Reason: reason}
		task.ReferenceTrusted, task.ReviewStatus, task.ReviewStage = false, "", ""
		return nil
	})
	return task, err
}
