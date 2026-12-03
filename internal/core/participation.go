package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
)

type Participation struct {
	ID           int64  `json:"id"`
	TaskID       int64  `json:"task_id"`
	VersionID    int64  `json:"version_id"`
	ResidentID   int64  `json:"resident_id"`
	Status       string `json:"status"`
	Report       string `json:"report,omitempty"`
	ReviewReason string `json:"review_reason,omitempty"`
}

const participationQuery = `SELECT p.id,p.task_id,p.version_id,p.resident_id,p.status,
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action='SUBMITTED' ORDER BY id DESC LIMIT 1),''),
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action<>'SUBMITTED' AND
	id > COALESCE((SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED'),0)
	ORDER BY id DESC LIMIT 1),'')
	FROM participations p JOIN tasks t ON t.id=p.task_id`

func scanParticipation(row scanner) (Participation, error) {
	var p Participation
	err := row.Scan(&p.ID, &p.TaskID, &p.VersionID, &p.ResidentID, &p.Status, &p.Report, &p.ReviewReason)
	return p, missing(err)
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
		p = Participation{TaskID: taskID, VersionID: task.VersionID, ResidentID: resident, Status: "IN_PROGRESS"}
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

func (s Store) Report(ctx context.Context, resident, id int64, body string) (p Participation, err error) {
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
		if _, err := s.step(ctx, tx, p, "report"); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
			VALUES (?,?,'SUBMITTED',?,?)`, id, resident, body, s.Now().Unix())
		if err != nil {
			return err
		}
		p.Status, p.Report, p.ReviewReason = "PENDING_REVIEW", body, ""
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
		if step.Type == kind {
			return step, nil
		}
	}
	return Step{}, ErrConflict
}

func (s Store) Review(ctx context.Context, organizer, id int64, action, reason string) (p Participation, err error) {
	status := map[string]string{"approve": "REWARDED", "return": "CHANGES_REQUESTED", "reject": "REJECTED"}[action]
	if status == "" || !textValid(reason, 2000) {
		return p, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND t.organizer_id=?", id, organizer))
		if err != nil {
			return err
		}
		if p.Status != "PENDING_REVIEW" {
			return ErrConflict
		}
		event := status
		if action == "approve" {
			event = "APPROVED"
			if err := s.credit(ctx, tx, p); err != nil {
				return err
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
		_, err = tx.ExecContext(ctx, "INSERT INTO verification_results(participation_id,step_id,evidence_json) VALUES (?,?,?)", id, step.ID, string(raw))
		if err != nil {
			return err
		}
		if err := s.credit(ctx, tx, p); err != nil {
			return err
		}
		p.Status = "REWARDED"
		_, err = tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", p.Status, id)
		return err
	})
	return p, err
}

func (s Store) credit(ctx context.Context, tx *sql.Tx, p Participation) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,participation_id,created_at)
		SELECT ?,points,?,? FROM task_versions WHERE id=?`, p.ResidentID, p.ID, s.Now().Unix(), p.VersionID)
	return err
}
