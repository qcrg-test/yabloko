package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
)

type Participation struct {
	ID              int64    `json:"id"`
	TaskID          int64    `json:"task_id"`
	VersionID       int64    `json:"version_id"`
	ResidentID      int64    `json:"resident_id"`
	Status          string   `json:"status"`
	Report          string   `json:"report,omitempty"`
	ReviewReason    string   `json:"review_reason,omitempty"`
	CompletedSteps  []string `json:"completed_steps"`
	AttachmentIDs   []int64  `json:"attachment_ids"`
	AttendancePhase string   `json:"attendance_phase,omitempty"`
}

const participationQuery = `SELECT p.id,p.task_id,p.version_id,p.resident_id,p.status,
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action='SUBMITTED' ORDER BY id DESC LIMIT 1),''),
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action<>'SUBMITTED' AND
	id > COALESCE((SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED'),0)
	ORDER BY id DESC LIMIT 1),''),
	(SELECT json_group_array(step_id) FROM verification_results WHERE participation_id=p.id),
	(SELECT json_group_array(attachment_id) FROM report_attachments WHERE report_id=
		(SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')),
	COALESCE((SELECT phase FROM attendance_events WHERE participation_id=p.id ORDER BY phase DESC LIMIT 1),'')
	FROM participations p JOIN tasks t ON t.id=p.task_id`

func scanParticipation(row scanner) (Participation, error) {
	var p Participation
	var steps, attachments string
	err := row.Scan(&p.ID, &p.TaskID, &p.VersionID, &p.ResidentID, &p.Status, &p.Report, &p.ReviewReason, &steps, &attachments, &p.AttendancePhase)
	if err != nil {
		return p, missing(err)
	}
	if err := json.Unmarshal([]byte(steps), &p.CompletedSteps); err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(attachments), &p.AttachmentIDs)
	return p, err
}

func (s Store) Enroll(ctx context.Context, resident, taskID int64) (p Participation, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.task_id=? AND p.resident_id=?", taskID, resident))
		if err != ErrMissing {
			return err
		}
		task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.status='PUBLISHED'", taskID))
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if now < task.StartsAt || now >= task.EndsAt {
			return ErrConflict
		}
		p = Participation{TaskID: taskID, VersionID: task.VersionID, ResidentID: resident, Status: "IN_PROGRESS", CompletedSteps: []string{}, AttachmentIDs: []int64{}}
		return tx.QueryRowContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
			VALUES (?,?,?,'IN_PROGRESS') RETURNING id`, resident, taskID, task.VersionID).Scan(&p.ID)
	})
	return p, err
}

func (s Store) Participations(ctx context.Context, actor Account, taskID int64) ([]Participation, error) {
	where := " WHERE p.resident_id=?"
	args := []any{actor.ID}
	if actor.Role == "organizer" {
		var owner int64
		if err := s.DB.QueryRowContext(ctx, "SELECT organizer_id FROM tasks WHERE id=?", taskID).Scan(&owner); err != nil {
			return nil, missing(err)
		}
		if owner != actor.ID {
			return nil, ErrMissing
		}
		where = " WHERE p.task_id=?"
		args = []any{taskID}
	}
	rows, err := s.DB.QueryContext(ctx, participationQuery+where+" ORDER BY p.id DESC", args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanParticipation)
}

func (s Store) Report(ctx context.Context, resident, id int64, body string, attachmentIDs []int64) (p Participation, err error) {
	body = strings.TrimSpace(body)
	if !textValid(body, 5000) {
		return p, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident))
		if err != nil {
			return err
		}
		if p.Status != "IN_PROGRESS" && p.Status != "CHANGES_REQUESTED" {
			return ErrConflict
		}
		step, err := s.step(ctx, tx, p, "report")
		if err != nil {
			return err
		}
		if len(attachmentIDs) > 3 || (step.PhotoRequired && len(attachmentIDs) == 0) {
			return ErrInvalid
		}
		var reportID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
			VALUES (?,?,'SUBMITTED',?,?) RETURNING id`, id, resident, body, s.Now().Unix()).Scan(&reportID)
		if err != nil {
			return err
		}
		seen := map[int64]bool{}
		for _, attachmentID := range attachmentIDs {
			if seen[attachmentID] {
				return ErrInvalid
			}
			seen[attachmentID] = true
			result, err := tx.ExecContext(ctx, `INSERT INTO report_attachments(report_id,attachment_id)
				SELECT ?,id FROM attachments WHERE id=? AND participation_id=? AND owner_id=?`, reportID, attachmentID, id, resident)
			if err != nil {
				return err
			}
			affected, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if affected != 1 {
				return ErrInvalid
			}
		}
		p.Status, p.Report, p.ReviewReason = "PENDING_REVIEW", body, ""
		p.AttachmentIDs = append([]int64{}, attachmentIDs...)
		_, err = tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", p.Status, id)
		return err
	})
	return p, err
}

func (s Store) step(ctx context.Context, tx *sql.Tx, p Participation, kind string) (Step, error) {
	var status, raw string
	var starts, ends int64
	err := tx.QueryRowContext(ctx, `SELECT t.status,v.starts_at,v.ends_at,v.verification_json
		FROM task_versions v JOIN tasks t ON t.id=v.task_id WHERE v.id=?`, p.VersionID).Scan(&status, &starts, &ends, &raw)
	if err != nil {
		return Step{}, err
	}
	now := s.Now().Unix()
	if status != "PUBLISHED" || now < starts || now >= ends {
		return Step{}, ErrConflict
	}
	steps, err := parseSteps(raw)
	if err != nil {
		return Step{}, err
	}
	for _, step := range steps {
		if slices.Contains(p.CompletedSteps, step.ID) {
			continue
		}
		if step.Type == kind {
			return step, nil
		}
		break
	}
	return Step{}, ErrConflict
}

func (s Store) Review(ctx context.Context, organizer, id int64, action, reason string) (p Participation, err error) {
	status := map[string]string{"approve": "REWARDED", "return": "CHANGES_REQUESTED", "reject": "REJECTED"}[action]
	if status == "" || !textValid(reason, 2000) {
		return p, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND t.organizer_id=? AND t.status<>'CANCELLED'", id, organizer))
		if err != nil {
			return err
		}
		if p.Status != "PENDING_REVIEW" {
			return ErrConflict
		}
		event := status
		if action == "approve" {
			event = "APPROVED"
			var raw string
			if err := tx.QueryRowContext(ctx, "SELECT verification_json FROM task_versions WHERE id=?", p.VersionID).Scan(&raw); err != nil {
				return err
			}
			steps, err := parseSteps(raw)
			if err != nil {
				return err
			}
			for _, step := range steps {
				if step.Type == "report" {
					if err := s.completeStep(ctx, tx, &p, step.ID, `{"review":"APPROVED"}`); err != nil {
						return err
					}
					status = p.Status
					break
				}
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
			VALUES (?,?,?,?,?)`, id, organizer, event, reason, s.Now().Unix())
		if err != nil {
			return err
		}
		p.Status, p.ReviewReason = status, reason
		_, err = tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", status, id)
		return err
	})
	return p, err
}

func (s Store) Survey(ctx context.Context, resident, id int64, answers map[string]string) (p Participation, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND p.resident_id=?", id, resident))
		if err != nil {
			return err
		}
		if p.Status != "IN_PROGRESS" {
			return ErrConflict
		}
		step, err := s.step(ctx, tx, p, "survey")
		if err != nil {
			return err
		}
		if len(answers) != len(step.Questions) {
			return ErrInvalid
		}
		for _, question := range step.Questions {
			valid := false
			for _, option := range question.Options {
				if answers[question.ID] == option.ID {
					valid = true
					break
				}
			}
			if !valid {
				return ErrInvalid
			}
		}
		raw, err := json.Marshal(answers)
		if err != nil {
			return err
		}
		return s.completeStep(ctx, tx, &p, step.ID, string(raw))
	})
	return p, err
}

func (s Store) completeStep(ctx context.Context, tx *sql.Tx, p *Participation, stepID, evidence string) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO verification_results(participation_id,step_id,evidence_json)
		VALUES (?,?,?)`, p.ID, stepID, evidence); err != nil {
		return err
	}
	p.CompletedSteps = append(p.CompletedSteps, stepID)
	var required int
	if err := tx.QueryRowContext(ctx, "SELECT json_array_length(verification_json) FROM task_versions WHERE id=?", p.VersionID).
		Scan(&required); err != nil {
		return err
	}
	p.Status = "IN_PROGRESS"
	if len(p.CompletedSteps) == required {
		if err := s.credit(ctx, tx, *p); err != nil {
			return err
		}
		p.Status = "REWARDED"
	}
	_, err := tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", p.Status, p.ID)
	return err
}

func (s Store) credit(ctx context.Context, tx *sql.Tx, p Participation) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,participation_id,created_at)
		SELECT ?,points,?,? FROM task_versions WHERE id=?`, p.ResidentID, p.ID, s.Now().Unix(), p.VersionID)
	return err
}
