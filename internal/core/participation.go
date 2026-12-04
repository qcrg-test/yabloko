package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type ReportDecision struct {
	ID        int64  `json:"id"`
	Action    string `json:"action"`
	Comment   string `json:"comment,omitempty"`
	CreatedAt int64  `json:"created_at"`
	Automatic bool   `json:"automatic,omitempty"`
	ReportID  int64  `json:"report_id,omitempty"`
}

type Participation struct {
	ID                  int64            `json:"id"`
	TaskID              int64            `json:"task_id"`
	VersionID           int64            `json:"version_id"`
	ResidentID          int64            `json:"resident_id"`
	Status              string           `json:"status"`
	Report              string           `json:"report,omitempty"`
	ReviewReason        string           `json:"review_reason,omitempty"`
	VerificationStatus  string           `json:"report_verification_status,omitempty"`
	VerificationOutcome string           `json:"report_verification_outcome,omitempty"`
	VerificationReason  string           `json:"report_verification_reason,omitempty"`
	AgentRecommendation string           `json:"agent_recommendation,omitempty"`
	AutomaticDecision   bool             `json:"automatic_decision,omitempty"`
	ReviewResult        string           `json:"review_result,omitempty"`
	AwardedPoints       int64            `json:"awarded_points,omitempty"`
	CompletedSteps      []string         `json:"completed_steps"`
	AttachmentIDs       []int64          `json:"attachment_ids"`
	ResidentName        string           `json:"resident_name,omitempty"`
	TaskTitle           string           `json:"task_title,omitempty"`
	ReportID            int64            `json:"report_id,omitempty"`
	ReviewHistory       []ReportDecision `json:"review_history,omitempty"`
	ReportAt            int64            `json:"report_at,omitempty"`
	AttendancePhase     string           `json:"attendance_phase,omitempty"`
}

const participationQuery = `SELECT p.id,p.task_id,p.version_id,p.resident_id,COALESCE(x.kind,p.status),
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action='SUBMITTED' ORDER BY id DESC LIMIT 1),''),
	COALESCE((SELECT body FROM report_events WHERE participation_id=p.id AND action<>'SUBMITTED' AND
	id > COALESCE((SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED'),0)
	ORDER BY id DESC LIMIT 1),''),
	(SELECT json_group_array(step_id) FROM verification_results WHERE participation_id=p.id),
	(SELECT json_group_array(attachment_id) FROM report_attachments WHERE report_id=
		(SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')),
	COALESCE((SELECT phase FROM attendance_events WHERE participation_id=p.id ORDER BY phase DESC LIMIT 1),''),
	(SELECT name FROM users WHERE id=p.resident_id),
	(SELECT title FROM task_versions WHERE id=p.version_id),
	COALESCE((SELECT created_at FROM report_events WHERE participation_id=p.id AND action='SUBMITTED' ORDER BY id DESC LIMIT 1),0)
	 ,COALESCE((SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED'),0),
	(SELECT json_group_array(json_object('id',id,'action',action,'comment',body,'created_at',created_at,'automatic',json(automatic),'report_id',report_id))
		FROM (SELECT e.id,e.action,e.body,e.created_at,
		  json(CASE WHEN EXISTS (SELECT 1 FROM report_verification_jobs WHERE decision_event_id=e.id) THEN 'true' ELSE 'false' END) AS automatic,
		  COALESCE((SELECT MAX(r.id) FROM report_events r WHERE r.participation_id=p.id AND r.action='SUBMITTED' AND r.id<e.id),0) AS report_id
		  FROM report_events e WHERE e.participation_id=p.id AND e.action<>'SUBMITTED' ORDER BY e.id DESC)),
	COALESCE((SELECT delta FROM point_transactions WHERE participation_id=p.id),0),
	COALESCE(j.status,''),COALESCE(json_extract(j.result_json,'$.decision.outcome'),''),
	COALESCE(json_extract(j.result_json,'$.decision.reason'),''),
	` + reportRecommendationSQL + `,
	j.decision_event_id IS NOT NULL
	FROM participations p JOIN tasks t ON t.id=p.task_id LEFT JOIN participation_exits x ON x.participation_id=p.id
	LEFT JOIN report_verification_jobs j ON j.report_id=(SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')`

func scanParticipation(row scanner) (Participation, error) {
	var p Participation
	var steps, attachments, history string
	err := row.Scan(&p.ID, &p.TaskID, &p.VersionID, &p.ResidentID, &p.Status, &p.Report, &p.ReviewReason, &steps, &attachments, &p.AttendancePhase, &p.ResidentName, &p.TaskTitle, &p.ReportAt, &p.ReportID, &history, &p.AwardedPoints, &p.VerificationStatus, &p.VerificationOutcome, &p.VerificationReason, &p.AgentRecommendation, &p.AutomaticDecision)
	if err != nil {
		return p, missing(err)
	}
	if err := json.Unmarshal([]byte(steps), &p.CompletedSteps); err != nil {
		return p, err
	}
	if err := json.Unmarshal([]byte(attachments), &p.AttachmentIDs); err != nil {
		return p, err
	}
	err = json.Unmarshal([]byte(history), &p.ReviewHistory)
	return p, err
}

func (s Store) Enroll(ctx context.Context, resident, taskID int64) (p Participation, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.task_id=? AND p.resident_id=?", taskID, resident))
		if err != ErrMissing {
			if p.Status == "EXCLUDED" || p.Status == "WITHDRAWN" {
				return ErrConflict
			}
			return err
		}
		task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.status='PUBLISHED'", taskID))
		if err != nil {
			return err
		}
		now := s.Now().Unix()
		if now >= task.EndsAt || (task.Capacity > 0 && task.Occupied >= task.Capacity) {
			return ErrConflict
		}
		p = Participation{TaskID: taskID, VersionID: task.VersionID, ResidentID: resident, Status: "IN_PROGRESS", CompletedSteps: []string{}, AttachmentIDs: []int64{}}
		if err := tx.QueryRowContext(ctx, `INSERT INTO participations(resident_id,task_id,version_id,status)
			VALUES (?,?,?,'IN_PROGRESS') RETURNING id`, resident, taskID, task.VersionID).Scan(&p.ID); err != nil {
			return err
		}
		if err := s.notification(ctx, tx, p, "ENROLLED", strconv.FormatInt(p.ID, 10), "Вы записались на мероприятие", task.Title); err != nil {
			return err
		}
		if task.StartsAt > now && task.StartsAt <= now+86400 {
			key := strconv.FormatInt(taskID, 10) + ":" + strconv.FormatInt(task.StartsAt, 10)
			return s.notification(ctx, tx, p, "REMINDER", key, "Скоро мероприятие", task.Title)
		}
		return nil
	})
	return p, err
}

func (s Store) Participations(ctx context.Context, actor Account, taskID int64) ([]Participation, error) {
	where := " WHERE p.resident_id=?"
	args := []any{actor.ID}
	if actor.Role == "organizer" {
		where = " WHERE t.organizer_id=?"
		args = []any{actor.ID}
		if taskID != 0 {
			var owner int64
			if err := s.DB.QueryRowContext(ctx, "SELECT organizer_id FROM tasks WHERE id=?", taskID).Scan(&owner); err != nil {
				return nil, missing(err)
			}
			if owner != actor.ID {
				return nil, ErrMissing
			}
			where += " AND p.task_id=?"
			args = append(args, taskID)
		}
	}

	rows, err := s.DB.QueryContext(ctx, participationQuery+where+" ORDER BY p.id DESC", args...)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanParticipation)
}

func (s Store) Report(ctx context.Context, resident, id int64, body string, attachmentIDs []int64) (p Participation, err error) {
	return s.submitEvidence(ctx, resident, id, "report", body, attachmentIDs, false)
}

func (s Store) SubmitEvidence(ctx context.Context, resident, id int64, kind string, attachmentIDs []int64) (Participation, error) {
	if kind != "photo" && kind != "manual" {
		return Participation{}, ErrInvalid
	}
	return s.submitEvidence(ctx, resident, id, kind, "", attachmentIDs, false)
}

func (s Store) submitEvidence(ctx context.Context, resident, id int64, kind, body string, attachmentIDs []int64, demo bool) (p Participation, err error) {
	body = strings.TrimSpace(body)
	if kind == "report" && !textValid(body, 5000) {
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
		step, err := s.step(ctx, tx, p, kind)
		if err != nil {
			return err
		}
		minimum, maximum := 0, 0
		switch kind {
		case "report":
			maximum = 5
			if step.PhotoRequired {
				minimum = 1
			}
		case "photo":
			minimum, maximum = step.PhotoMin, step.PhotoMax
			if len(attachmentIDs) == 0 && !step.PhotoRequired {
				minimum = 0
			}
		}
		if len(attachmentIDs) < minimum || len(attachmentIDs) > maximum {
			return ErrInvalid
		}
		var reportID int64
		err = tx.QueryRowContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at,report_step_id)
			VALUES (?,?,'SUBMITTED',?,?,?) RETURNING id`, id, resident, body, s.Now().Unix(), step.ID).Scan(&reportID)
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
		if demo {
			if _, err := tx.ExecContext(ctx, `INSERT INTO demo_seed_runs(key) VALUES (?)`, fmt.Sprintf("%s%d", refreshReportKey, reportID)); err != nil {
				return err
			}
		}
		p.Status, p.Report, p.ReviewReason = "PENDING_REVIEW", body, ""
		p.ReportID, p.ReportAt = reportID, s.Now().Unix()
		p.AttachmentIDs = append([]int64{}, attachmentIDs...)
		if _, err := tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", p.Status, id); err != nil {
			return err
		}
		return s.enqueueReportReview(ctx, tx, p)
	})
	return p, err
}

func (s Store) step(ctx context.Context, tx *sql.Tx, p Participation, kinds ...string) (Step, error) {
	var status, raw string
	var starts, ends, deadline int64
	err := tx.QueryRowContext(ctx, `SELECT t.status,current.starts_at,current.ends_at,COALESCE(current.report_due_at,current.ends_at),v.verification_json
		FROM task_versions v JOIN tasks t ON t.id=v.task_id JOIN task_versions current ON current.id=t.current_version_id WHERE v.id=?`, p.VersionID).Scan(&status, &starts, &ends, &deadline, &raw)
	if err != nil {
		return Step{}, err
	}
	now := s.Now().Unix()
	if status != "PUBLISHED" || now < starts || now >= deadline {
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
		if slices.Contains(kinds, step.Type) && (now < ends || (step.Type != "code" && step.Type != "attendance")) {
			return step, nil
		}
		break
	}
	return Step{}, ErrConflict
}

func (s Store) Review(ctx context.Context, organizer, id, reportID int64, action, reason string) (p Participation, err error) {
	reason = strings.TrimSpace(reason)
	if !slices.Contains([]string{"approve", "return", "reject"}, action) || len(reason) > 2000 || reportID < 0 {
		return p, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND t.organizer_id=? AND t.status<>'CANCELLED'", id, organizer))
		if err != nil {
			return err
		}
		if reportID != 0 && p.ReportID != reportID {
			return ErrConflict
		}
		if _, err := s.applyReportReview(ctx, tx, &p, organizer, action, reason, false); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE report_verification_jobs
			SET status='CANCELLED',claim_token=NULL,lease_until=NULL
			WHERE report_id=? AND status IN ('QUEUED','RUNNING')`, p.ReportID)
		return err
	})
	return p, err
}

func (s Store) applyReportReview(ctx context.Context, tx *sql.Tx, p *Participation, organizer int64, action, reason string, automatic bool) (int64, error) {
	status := "CHANGES_REQUESTED"
	if p.Status != "PENDING_REVIEW" {
		return 0, ErrConflict
	}
	event := status
	if action == "reject" {
		event = "REJECTED"
	}
	if action == "approve" {
		event = "APPROVED"
		applied := false
		var raw string
		if err := tx.QueryRowContext(ctx, "SELECT verification_json FROM task_versions WHERE id=?", p.VersionID).Scan(&raw); err != nil {
			return 0, err
		}
		steps, err := parseSteps(raw)
		if err != nil {
			return 0, err
		}
		for _, step := range steps {
			if slices.Contains(p.CompletedSteps, step.ID) {
				continue
			}
			if slices.Contains([]string{"report", "photo", "manual"}, step.Type) {
				if err := s.completeStep(ctx, tx, p, step.ID, `{"review":"APPROVED"}`); err != nil {
					return 0, err
				}
				status = p.Status
				applied = true
				break
			}
			return 0, ErrConflict
		}
		if !applied {
			return 0, ErrConflict
		}
	}
	var eventID int64
	err := tx.QueryRowContext(ctx, `INSERT INTO report_events(participation_id,actor_id,action,body,created_at)
		VALUES (?,?,?,?,?) RETURNING id`, p.ID, organizer, event, reason, s.Now().Unix()).Scan(&eventID)
	if err != nil {
		return 0, err
	}
	if err := s.reviewNotification(ctx, tx, *p, eventID, event, reason, automatic); err != nil {
		return 0, err
	}
	p.ReviewHistory = append([]ReportDecision{{ID: eventID, Action: event, Comment: reason,
		CreatedAt: s.Now().Unix(), Automatic: automatic, ReportID: p.ReportID}}, p.ReviewHistory...)
	p.Status, p.ReviewReason = status, reason
	_, err = tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", status, p.ID)
	return eventID, err
}

func (s Store) ExitParticipation(ctx context.Context, actor Account, id int64) (p Participation, err error) {
	kind, match := "WITHDRAWN", "p.resident_id"
	if actor.Role == "organizer" {
		kind, match = "EXCLUDED", "t.organizer_id"
	} else if actor.Role != "resident" {
		return p, ErrMissing
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err = scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=? AND "+match+"=?", id, actor.ID))
		if err != nil || p.Status == kind {
			return err
		}
		if p.Status == "EXCLUDED" || p.Status == "WITHDRAWN" || (kind == "WITHDRAWN" && p.Status == "REWARDED") {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO participation_exits(participation_id,actor_id,kind,created_at)
			VALUES (?,?,?,?)`, id, actor.ID, kind, s.Now().Unix()); err != nil {
			return err
		}
		p.Status = kind
		if kind == "EXCLUDED" {
			return s.notification(ctx, tx, p, "PARTICIPANT_EXCLUDED", strconv.FormatInt(id, 10),
				"Вы исключены из задания", p.TaskTitle)
		}
		return nil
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
		if err := s.credit(ctx, tx, p); err != nil {
			return err
		}
		p.Status = "REWARDED"
	}
	_, err := tx.ExecContext(ctx, "UPDATE participations SET status=? WHERE id=?", p.Status, p.ID)
	return err
}

func (s Store) credit(ctx context.Context, tx *sql.Tx, p *Participation) error {
	if err := tx.QueryRowContext(ctx, `INSERT INTO point_transactions(resident_id,delta,participation_id,created_at)
		SELECT ?,points,?,? FROM task_versions WHERE id=? RETURNING delta`,
		p.ResidentID, p.ID, s.Now().Unix(), p.VersionID).Scan(&p.AwardedPoints); err != nil {
		return err
	}
	return s.notification(ctx, tx, *p, "POINTS_EARNED", strconv.FormatInt(p.ID, 10), "Баллы начислены", pointsMessage(p.AwardedPoints))
}
