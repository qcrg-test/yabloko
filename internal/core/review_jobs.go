package core

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/semantic"
)

const reviewTimeout = 2 * time.Minute
const reviewLease = reviewTimeout + 15*time.Second

type reviewJob struct {
	id              int64
	settingsVersion int64
	settings        moderation.Settings
	token           string
	input           moderation.ReviewInput
}

type ReviewAuthor struct {
	Name         string `json:"name"`
	Organization string `json:"organization,omitempty"`
}

type ReviewRun struct {
	VersionID     int64            `json:"version_id"`
	Status        string           `json:"status"`
	TaskStatus    string           `json:"task_status"`
	PolicyVersion string           `json:"policy_version,omitempty"`
	Rules         []RuleCheck      `json:"rules"`
	History       []DecisionRecord `json:"history"`
	Author        ReviewAuthor     `json:"author"`
	moderation.ReviewResult
}

func (s Store) ReviewRun(ctx context.Context, taskID int64) (run ReviewRun, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		var raw, rules string
		err := tx.QueryRowContext(ctx, `SELECT t.current_version_id,t.status,COALESCE(j.status,'NONE'),
			COALESCE(j.result_json,'{}'),COALESCE(x.policy_version,''),COALESCE(x.checks_json,'[]'),u.name,`+OrganizationNameSQL+`
			FROM tasks t JOIN users u ON u.id=t.organizer_id
			LEFT JOIN verification_jobs j ON j.version_id=t.current_version_id
			LEFT JOIN moderation_submission_trace x ON x.version_id=t.current_version_id
			WHERE t.id=? AND t.status<>'DRAFT'`, taskID).
			Scan(&run.VersionID, &run.TaskStatus, &run.Status, &raw, &run.PolicyVersion, &rules, &run.Author.Name, &run.Author.Organization)
		if err != nil {
			return missing(err)
		}
		if err := json.Unmarshal([]byte(raw), &run.ReviewResult); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(rules), &run.Rules); err != nil {
			return err
		}
		run.History, err = decisionHistory(ctx, tx, taskID)
		return err
	})
	if run.Agents == nil {
		run.Agents = []moderation.SpecialistResult{}
	}
	return run, err
}

func (s Store) ReleasePendingReviews(ctx context.Context) error {
	return s.transaction(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status='HUMAN_REVIEW'
			WHERE status IN ('SUBMITTED','VERIFYING') AND current_version_id IN
				(SELECT version_id FROM verification_jobs WHERE status IN ('QUEUED','RUNNING'))`); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='FAILED',lease_until=NULL,claim_token=NULL
			WHERE status IN ('QUEUED','RUNNING')`)
		return err
	})
}

func (s Store) RunReviewWorker(ctx context.Context, reviewer moderation.Reviewer, embedder *semantic.Ollama) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		job, err := s.claimReview(ctx)
		switch {
		case ctx.Err() != nil:
			return
		case err != nil:
			if !errors.Is(err, sql.ErrNoRows) {
				slog.Error("claim moderation job", "error", err)
			}
		default:
			s.runReview(ctx, job, reviewer, embedder)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Store) runReview(ctx context.Context, job reviewJob, reviewer moderation.Reviewer, embedder *semantic.Ollama) {
	jobContext, cancel := context.WithTimeout(ctx, reviewTimeout)
	defer cancel()
	var report *moderation.SemanticReview
	if embedder != nil {
		if !s.markReviewStage(jobContext, job, "L1") {
			return
		}
		semanticContext, semanticCancel := context.WithTimeout(jobContext, 35*time.Second)
		var err error
		report, err = s.semanticReview(semanticContext, embedder, job)
		semanticCancel()
		if err != nil {
			slog.Warn("semantic review unavailable", "version_id", job.input.VersionID, "error", err)
		} else {
			published, err := s.publishFromReference(jobContext, job, report)
			if err != nil {
				slog.Error("persist semantic decision", "version_id", job.input.VersionID, "error", err)
			}
			if published {
				return
			}
		}
	}
	var result moderation.ReviewResult
	var reviewErr error
	if reviewer != nil {
		if !s.markReviewStage(ctx, job, "L2") {
			return
		}
		result, reviewErr = reviewer.Review(jobContext, job.input)
	}
	if ctx.Err() != nil {
		return
	}
	if reviewErr != nil {
		slog.Warn("moderation review incomplete", "version_id", job.input.VersionID, "error", reviewErr)
	}
	result.Semantic = report
	if err := s.finishReview(ctx, job, result, reviewErr != nil ||
		(reviewer == nil && (report == nil || report.Status != "SEARCHED"))); err != nil {
		slog.Error("persist moderation review", "version_id", job.input.VersionID, "error", err)
	}
}

func (s Store) markReviewStage(ctx context.Context, job reviewJob, stage string) bool {
	result, err := s.DB.ExecContext(ctx, `UPDATE verification_jobs SET active_stage=?
		WHERE id=? AND status='RUNNING' AND claim_token=? AND lease_until>?`, stage, job.id, job.token, s.Now().Unix())
	if err != nil {
		slog.Error("record moderation stage", "stage", stage, "error", err)
		return false
	}
	count, err := result.RowsAffected()
	return err == nil && count == 1
}

func (s Store) claimReview(ctx context.Context) (reviewJob, error) {
	return s.claimReviewVersion(ctx, 0)
}

func (s Store) claimReviewVersion(ctx context.Context, version int64) (job reviewJob, err error) {
	noJob := false
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		now := s.Now()
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status='HUMAN_REVIEW' WHERE status='VERIFYING'
			AND current_version_id IN (SELECT version_id FROM verification_jobs
				WHERE status='RUNNING' AND attempts=2 AND lease_until<=? AND (?=0 OR version_id=?))`, now.Unix(), version, version); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='FAILED',lease_until=NULL,claim_token=NULL
			WHERE status='RUNNING' AND attempts=2 AND lease_until<=? AND (?=0 OR version_id=?)`, now.Unix(), version, version); err != nil {
			return err
		}
		var methodJSON, workJSON string
		err := tx.QueryRowContext(ctx, `SELECT j.id,v.id,v.title,v.description,v.category,v.location,v.points,v.verification_json,v.customer,v.expected_minutes, `+workTypeJSON+`
			FROM verification_jobs j JOIN task_versions v ON v.id=j.version_id
			JOIN tasks t ON t.id=v.task_id AND t.current_version_id=v.id
			WHERE t.status IN ('SUBMITTED','VERIFYING') AND j.attempts<2 AND (?=0 OR v.id=?)
			AND ((j.status='QUEUED' AND j.available_at<=?) OR (j.status='RUNNING' AND j.lease_until<=?))
			ORDER BY j.id LIMIT 1`, version, version, now.Unix(), now.Unix()).Scan(&job.id, &job.input.VersionID, &job.input.Title,
			&job.input.Description, &job.input.Category, &job.input.Location, &job.input.Points, &methodJSON, &job.input.Customer, &job.input.ExpectedMinutes, &workJSON)
		if errors.Is(err, sql.ErrNoRows) {
			noJob = true
			return nil
		}
		if err != nil {
			return err
		}
		var workTypes []WorkType
		if err := json.Unmarshal([]byte(workJSON), &workTypes); err != nil {
			return err
		}
		for _, work := range workTypes {
			job.input.WorkTypes = append(job.input.WorkTypes, work.Name)
		}

		steps, err := parseSteps(methodJSON)
		if err != nil {
			return err
		}
		if len(steps) > 0 {
			job.input.Method = steps[0].Type
		}
		job.input.MaxPoints, job.input.PolicyVersion = s.Policy.MaxPoints, s.Policy.Version
		config, err := readReviewConfig(ctx, tx)
		if err != nil {
			return err
		}
		job.settingsVersion = config.Version
		job.settings = config.Effective(job.input.Category)
		if s.Policy.ProhibitedCategory(job.input.Category) {
			job.input.ProhibitedRule = moderation.ProhibitedCategoryRule
		}
		var token [16]byte
		rand.Read(token[:])
		job.token = hex.EncodeToString(token[:])
		if version != 0 {
			job.token = "offline-demo-" + job.token
		}
		if _, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='RUNNING',attempts=attempts+1,active_stage=NULL,
			lease_until=?,claim_token=? WHERE id=?`, now.Add(reviewLease).Unix(), job.token, job.id); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "UPDATE tasks SET status='VERIFYING' WHERE current_version_id=?", job.input.VersionID)
		return err
	})
	if err == nil && noJob {
		err = sql.ErrNoRows
	}
	return job, err
}

func (s Store) finishReview(ctx context.Context, job reviewJob, result moderation.ReviewResult, failed bool) error {
	status := "DONE"
	if failed {
		status = "FAILED"
	}
	result.Automation = &moderation.AutomationSnapshot{
		SettingsVersion: job.settingsVersion,
		ApproveEnabled:  job.settings.AgentApproveEnabled, ApproveThreshold: job.settings.AgentApproveThreshold,
		RejectEnabled: job.settings.AgentRejectEnabled, RejectThreshold: job.settings.AgentRejectThreshold,
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		update, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status=?,model=?,lease_until=NULL,claim_token=NULL
			WHERE id=? AND status='RUNNING' AND claim_token=? AND lease_until>?
			AND EXISTS (SELECT 1 FROM tasks WHERE current_version_id=? AND status='VERIFYING')`,
			status, result.Model, job.id, job.token, s.Now().Unix(), job.input.VersionID)
		if err != nil {
			return err
		}
		count, err := update.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		outcome := "HUMAN_REVIEW"
		if failed {
			result.RouteReason = "Автоматическая проверка недоступна или проверка агентов не подтверждена инструментами."
		} else {
			outcome, err = s.commitAgentDecision(ctx, tx, job, &result)
			if err != nil {
				return err
			}
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return err
		}
		if !failed && outcome == "HUMAN_REVIEW" && len(result.Agents) > 0 {
			if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,outcome,source,reason,evidence_json,
				policy_version,settings_version,created_at) VALUES (?,'HUMAN_REVIEW','AGENT',?,?,?,?,?)`,
				job.input.VersionID, result.RouteReason, string(raw), s.Policy.Version, job.settingsVersion, s.Now().Unix()); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, "UPDATE verification_jobs SET result_json=? WHERE id=?", string(raw), job.id); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "UPDATE tasks SET status=? WHERE current_version_id=?", outcome, job.input.VersionID); err != nil {
			return err
		}
		return s.taskDecisionNotification(ctx, tx, job.input.VersionID, outcome)
	})
}
