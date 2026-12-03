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
	token           string
	input           moderation.ReviewInput
}

type ReviewRun struct {
	VersionID int64  `json:"version_id"`
	Status    string `json:"status"`
	moderation.ReviewResult
}

func (s Store) ReviewRun(ctx context.Context, taskID int64) (ReviewRun, error) {
	var run ReviewRun
	var raw string
	err := s.DB.QueryRowContext(ctx, `SELECT t.current_version_id,COALESCE(j.status,'NONE'),
		COALESCE(j.result_json,'{}') FROM tasks t LEFT JOIN verification_jobs j ON j.version_id=t.current_version_id
		WHERE t.id=? AND t.status<>'DRAFT'`, taskID).Scan(&run.VersionID, &run.Status, &raw)
	if err != nil {
		return run, missing(err)
	}
	err = json.Unmarshal([]byte(raw), &run.ReviewResult)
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

func (s Store) claimReview(ctx context.Context) (job reviewJob, err error) {
	noJob := false
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		now := s.Now()
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET status='HUMAN_REVIEW' WHERE status='VERIFYING'
			AND current_version_id IN (SELECT version_id FROM verification_jobs
				WHERE status='RUNNING' AND attempts=2 AND lease_until<=?)`, now.Unix()); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='FAILED',lease_until=NULL,claim_token=NULL
			WHERE status='RUNNING' AND attempts=2 AND lease_until<=?`, now.Unix()); err != nil {
			return err
		}
		var methodJSON string
		err := tx.QueryRowContext(ctx, `SELECT j.id,v.id,v.title,v.description,v.category,v.location,v.points,v.verification_json
			FROM verification_jobs j JOIN task_versions v ON v.id=j.version_id
			JOIN tasks t ON t.id=v.task_id AND t.current_version_id=v.id
			WHERE t.status IN ('SUBMITTED','VERIFYING') AND j.attempts<2
			AND ((j.status='QUEUED' AND j.available_at<=?) OR (j.status='RUNNING' AND j.lease_until<=?))
			ORDER BY j.id LIMIT 1`, now.Unix(), now.Unix()).Scan(&job.id, &job.input.VersionID, &job.input.Title,
			&job.input.Description, &job.input.Category, &job.input.Location, &job.input.Points, &methodJSON)
		if errors.Is(err, sql.ErrNoRows) {
			noJob = true
			return nil
		}
		if err != nil {
			return err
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
		if s.Policy.ProhibitedCategory(job.input.Category) {
			job.input.ProhibitedRule = moderation.ProhibitedCategoryRule
		}
		var token [16]byte
		rand.Read(token[:])
		job.token = hex.EncodeToString(token[:])
		if _, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status='RUNNING',attempts=attempts+1,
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
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	status := "DONE"
	if failed {
		status = "FAILED"
	}
	return s.transaction(ctx, func(tx *sql.Tx) error {
		update, err := tx.ExecContext(ctx, `UPDATE verification_jobs SET status=?,model=?,result_json=?,lease_until=NULL,claim_token=NULL
			WHERE id=? AND status='RUNNING' AND claim_token=? AND lease_until>?
			AND EXISTS (SELECT 1 FROM tasks WHERE current_version_id=? AND status='VERIFYING')`,
			status, result.Model, string(raw), job.id, job.token, s.Now().Unix(), job.input.VersionID)
		if err != nil {
			return err
		}
		count, err := update.RowsAffected()
		if err != nil || count == 0 {
			return err
		}
		outcome := "HUMAN_REVIEW"
		if !failed {
			outcome, err = s.commitAgentDecision(ctx, tx, job, result)
			if err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "UPDATE tasks SET status=? WHERE current_version_id=?", outcome, job.input.VersionID)
		return err
	})
}
