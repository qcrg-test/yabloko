package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

const reportTimeout = 9 * time.Minute
const reportAttempts = 2

type reportJob struct {
	ReportID, ParticipationID, VersionID, EventVersionID int64
	Attempt                                              int
	Token                                                string
}

type ReportTrace struct {
	Origin           string                      `json:"origin,omitempty"`
	Status           string                      `json:"status"`
	Attempt          int                         `json:"attempt"`
	Agents           []reportverify.Finding      `json:"agents,omitempty"`
	Photos           []reportverify.PhotoFinding `json:"photos,omitempty"`
	Model            string                      `json:"model,omitempty"`
	Settings         *reportverify.Settings      `json:"settings,omitempty"`
	Policy           *reportverify.Policy        `json:"policy,omitempty"`
	Checks           []reportverify.Check        `json:"checks,omitempty"`
	Vision           bool                        `json:"vision"`
	VisualRequired   bool                        `json:"visual_required"`
	AttachmentsValid bool                        `json:"attachments_valid"`
	TextDuplicate    bool                        `json:"text_duplicate"`
	PhotoDuplicate   bool                        `json:"photo_duplicate"`
	Decision         *reportverify.Decision      `json:"decision,omitempty"`
}

func (s Store) enqueueReportReview(ctx context.Context, tx *sql.Tx, p Participation) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO report_verification_jobs(report_id,participation_id,version_id,event_version_id,status,available_at)
		SELECT ?,p.id,v.id,t.current_version_id,'QUEUED',? FROM participations p
		JOIN tasks t ON t.id=p.task_id JOIN task_versions v ON v.id=p.version_id
		WHERE p.id=? AND json_extract(v.report_verification_json,'$.enabled')=1
		ON CONFLICT(report_id) DO NOTHING`, p.ReportID, s.Now().Unix(), p.ID)
	return err
}

func (s Store) RunReportWorker(ctx context.Context, reviewer reportverify.Reviewer) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		err := s.processReportReview(ctx, reviewer)
		if err != nil && !errors.Is(err, sql.ErrNoRows) && ctx.Err() == nil {
			slog.Warn("report verification worker", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Store) claimReport(ctx context.Context) (job reportJob, err error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return job, err
	}
	job.Token = hex.EncodeToString(token[:])
	var empty bool
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		now := s.Now()
		if _, err := tx.ExecContext(ctx, `UPDATE report_verification_jobs SET status='FAILED',lease_until=NULL,claim_token=NULL
			WHERE status='RUNNING' AND attempts>=? AND lease_until<=?`, reportAttempts, now.Unix()); err != nil {
			return err
		}
		err := tx.QueryRowContext(ctx, `UPDATE report_verification_jobs SET status='RUNNING',attempts=attempts+1,lease_until=?,claim_token=?
			WHERE report_id=(SELECT report_id FROM report_verification_jobs WHERE attempts<?
			  AND ((status='QUEUED' AND available_at<=?) OR (status='RUNNING' AND lease_until<=?))
			  ORDER BY available_at,report_id LIMIT 1)
			RETURNING report_id,participation_id,version_id,event_version_id,attempts`,
			now.Add(reportTimeout+15*time.Second).Unix(), job.Token, reportAttempts, now.Unix(), now.Unix()).
			Scan(&job.ReportID, &job.ParticipationID, &job.VersionID, &job.EventVersionID, &job.Attempt)
		if errors.Is(err, sql.ErrNoRows) {
			empty = true
			return nil
		}
		return err
	})
	if err == nil && empty {
		err = sql.ErrNoRows
	}
	return job, err
}

func (s Store) processReportReview(ctx context.Context, reviewer reportverify.Reviewer) error {
	job, err := s.claimReport(ctx)
	if err != nil {
		return err
	}
	runCtx, cancel := context.WithTimeout(ctx, reportTimeout)
	defer cancel()
	vision := reviewer != nil && reviewer.SupportsReportImages()
	snapshot, snapErr := s.reportSnapshot(runCtx, job, vision)
	var result reportverify.Result
	reviewErr := snapErr
	if snapErr == nil {
		if reviewer == nil {
			reviewErr = errors.New("report reviewer unavailable")
		} else {
			result, reviewErr = reviewer.ReviewReport(runCtx, snapshot)
		}
	}
	if ctx.Err() != nil {
		// A stopped worker leaves its bounded lease recoverable.
		return ctx.Err()
	}
	trace := ReportTrace{
		Model: result.Model, Agents: result.Agents, Photos: result.Photos, Attempt: job.Attempt,
		Policy: &s.ReportPolicy, Checks: snapshot.Objective,
		Vision: slices.ContainsFunc(result.Photos, func(photo reportverify.PhotoFinding) bool {
			return photo.AnalysisStatus == "analyzed" || photo.AnalysisStatus == "unusable"
		}),
		VisualRequired: snapshot.RequiresVisual, AttachmentsValid: snapshot.AttachmentsValid,
		TextDuplicate: snapshot.TextDuplicate, PhotoDuplicate: snapshot.PhotoDuplicate,
	}
	if snapshot.Settings.Enabled {
		trace.Settings = &snapshot.Settings
	}
	if reviewErr != nil {
		trace.Status = "FAILED"
		trace.Decision = &reportverify.Decision{Outcome: "MANUAL", Reason: "Автоматическая проверка недоступна. Решение принимает организатор"}
		if reviewer != nil && snapErr == nil && job.Attempt < reportAttempts {
			trace.Status = "QUEUED"
		}
	} else {
		trace.Status = "DONE"
		decision := reportverify.Decide(snapshot, result, s.ReportPolicy)
		trace.Decision = &decision
	}
	return s.finishReport(ctx, job, snapshot, trace)
}

func (s Store) finishReport(ctx context.Context, job reportJob, snapshot reportverify.Snapshot, trace ReportTrace) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		now := s.Now()
		var lease int64
		err := tx.QueryRowContext(ctx, `SELECT lease_until FROM report_verification_jobs
			WHERE report_id=? AND status='RUNNING' AND claim_token=?`, job.ReportID, job.Token).Scan(&lease)
		if errors.Is(err, sql.ErrNoRows) || (err == nil && lease <= now.Unix()) {
			trace.Status = "CANCELLED"
			trace.Decision = &reportverify.Decision{Outcome: "MANUAL", Reason: "Запуск устарел или отчёт уже обработан"}
			return saveReportAttempt(ctx, tx, job, trace, now.Unix())
		}
		if err != nil {
			return err
		}

		var currentVersion, organizer int64
		var taskStatus, category string
		p, err := scanParticipation(tx.QueryRowContext(ctx, participationQuery+" WHERE p.id=?", job.ParticipationID))
		if err != nil {
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT t.current_version_id,t.organizer_id,t.status,v.category FROM tasks t JOIN task_versions v ON v.id=t.current_version_id WHERE t.id=?", p.TaskID).
			Scan(&currentVersion, &organizer, &taskStatus, &category); err != nil {
			return err
		}
		if p.ReportID != job.ReportID || p.VersionID != job.VersionID || p.Status != "PENDING_REVIEW" ||
			taskStatus != "PUBLISHED" || currentVersion != job.EventVersionID || currentVersion != job.VersionID {
			trace.Status = "CANCELLED"
			trace.Decision = &reportverify.Decision{Outcome: "MANUAL", Reason: "Отчёт, участие или редакция задания изменились"}
		}
		if trace.Status == "DONE" && s.Policy.ProhibitedCategory(category) {
			trace.Decision = &reportverify.Decision{Outcome: "MANUAL", Reason: "Политика категории требует решения организатора"}
		}

		var decisionEventID int64
		if trace.Status == "DONE" && trace.Decision.Outcome != "MANUAL" {
			textDuplicate, photoDuplicate, err := reportDuplicates(ctx, tx, job, snapshot.Body)
			if err != nil {
				return err
			}
			if textDuplicate || photoDuplicate {
				trace.TextDuplicate, trace.PhotoDuplicate = textDuplicate, photoDuplicate
				trace.Decision = &reportverify.Decision{Outcome: "MANUAL", Reason: "Обнаружен повтор доказательства. Требуется проверка организатором"}
			} else {
				action := "approve"
				if trace.Decision.Outcome == "REJECTED" {
					action = "reject"
				}
				decisionEventID, err = s.applyReportReview(ctx, tx, &p, organizer, action, trace.Decision.Reason, true)
				if err != nil {
					return err
				}
			}
		}

		if err := saveReportAttempt(ctx, tx, job, trace, now.Unix()); err != nil {
			return err
		}
		payload, err := json.Marshal(trace)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE report_verification_jobs SET status=?,available_at=?,lease_until=NULL,claim_token=NULL,
			decision_event_id=NULLIF(?,0),result_json=? WHERE report_id=?`,
			trace.Status, now.Add(3*time.Second).Unix(), decisionEventID, string(payload), job.ReportID)
		return err
	})
}

func saveReportAttempt(ctx context.Context, tx *sql.Tx, job reportJob, trace ReportTrace, finished int64) error {
	payload, err := json.Marshal(trace)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO report_verification_attempts(report_id,attempt,result_json,finished_at)
		VALUES (?,?,?,?) ON CONFLICT(report_id,attempt) DO NOTHING`, job.ReportID, job.Attempt, string(payload), finished)
	return err
}

type ReportAudit struct {
	Status   string        `json:"status"`
	Latest   ReportTrace   `json:"latest"`
	Attempts []ReportTrace `json:"attempts"`
}

func (s Store) OrganizerReportAudit(ctx context.Context, organizer, reportID int64) (audit ReportAudit, err error) {
	var raw string
	err = s.DB.QueryRowContext(ctx, `SELECT j.status,j.result_json FROM report_verification_jobs j
		JOIN participations p ON p.id=j.participation_id JOIN tasks t ON t.id=p.task_id
		WHERE j.report_id=? AND t.organizer_id=?`, reportID, organizer).Scan(&audit.Status, &raw)
	if err != nil {
		return audit, missing(err)
	}
	if err := json.Unmarshal([]byte(raw), &audit.Latest); err != nil {
		return audit, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT result_json FROM report_verification_attempts
		WHERE report_id=? ORDER BY attempt DESC`, reportID)
	if err != nil {
		return audit, err
	}
	audit.Attempts, err = collect(rows, func(row scanner) (trace ReportTrace, err error) {
		var raw string
		if err = row.Scan(&raw); err != nil {
			return trace, err
		}
		err = json.Unmarshal([]byte(raw), &trace)
		return trace, err
	})
	return audit, err
}
