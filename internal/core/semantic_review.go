package core

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/semantic"
)

const preprocessing = "civic-task-v1"

type referenceSnapshot struct {
	version                                                            int64
	title, description, category, location, verification, organization string
	points, start, end, reportDue                                      int64
	schedule, workTypeIDs, customer, reportVerification                string
	capacity, expectedMinutes                                          int64
	workTypes                                                          []string
}

const snapshotColumns = "v.id,v.title,v.description,v.category,v.location,v.verification_json," + OrganizationNameSQL + ",v.points,v.starts_at,v.ends_at,v.schedule,COALESCE(v.report_due_at,v.ends_at),v.capacity,v.customer,v.expected_minutes,CASE WHEN json_extract(v.report_verification_json,'$.enabled') THEN v.report_verification_json ELSE '' END,(SELECT json_group_array(work_type_id) FROM (SELECT work_type_id FROM task_work_types WHERE version_id=v.id ORDER BY work_type_id))," + workTypeJSON
const snapshotTables = "task_versions v JOIN tasks t ON t.id=v.task_id JOIN users u ON u.id=t.organizer_id"

func scanSnapshot(row scanner) (referenceSnapshot, error) {
	var r referenceSnapshot
	var workJSON string
	err := row.Scan(&r.version, &r.title, &r.description, &r.category, &r.location, &r.verification, &r.organization,
		&r.points, &r.start, &r.end, &r.schedule, &r.reportDue, &r.capacity, &r.customer, &r.expectedMinutes, &r.reportVerification, &r.workTypeIDs, &workJSON)
	if err != nil {
		return r, err
	}
	var works []WorkType
	if err := json.Unmarshal([]byte(workJSON), &works); err != nil {
		return r, err
	}
	for _, work := range works {
		r.workTypes = append(r.workTypes, work.Name)
	}
	return r, nil
}

func canonical(reference referenceSnapshot) string {
	return strings.Join([]string{
		normalize(reference.category), normalize(reference.title), normalize(reference.description),
		normalize(reference.location), normalize(reference.verification),
	}, "\n")
}

func differences(current, anchor referenceSnapshot) []string {
	fields := []struct {
		field     string
		different bool
	}{
		{"title", strings.TrimSpace(current.title) != strings.TrimSpace(anchor.title)},
		{"description", strings.TrimSpace(current.description) != strings.TrimSpace(anchor.description)},
		{"category", current.category != anchor.category},
		{"location", strings.TrimSpace(current.location) != strings.TrimSpace(anchor.location)},
		{"verification", current.verification != anchor.verification},
		{"organization", current.organization == "" || current.organization != anchor.organization},
		{"customer", current.customer != anchor.customer},
		{"report_verification", current.reportVerification != anchor.reportVerification},
		{"expected_minutes", current.expectedMinutes != anchor.expectedMinutes},
		{"points", current.points != anchor.points},
		{"duration", current.end-current.start != anchor.end-anchor.start},
		{"schedule", current.schedule != anchor.schedule},
		{"work_types", current.workTypeIDs != anchor.workTypeIDs},
		{"capacity", current.capacity != anchor.capacity},
		{"report_window", current.reportDue-current.end != anchor.reportDue-anchor.end},
		{"event_day", (current.start+10800)/86400 == (anchor.start+10800)/86400},
	}
	changed := make([]string, 0)
	for _, field := range fields {
		if field.different {
			changed = append(changed, field.field)
		}
	}
	return changed
}

func (s Store) semanticReview(ctx context.Context, source *semantic.Ollama, job reviewJob) (*moderation.SemanticReview, error) {
	config, err := s.ReviewConfig(ctx)
	if err != nil {
		return nil, err
	}
	settings := config.Effective(job.input.Category)
	report := &moderation.SemanticReview{Status: "UNAVAILABLE", Model: source.Model, Preprocessing: preprocessing,
		Threshold: settings.Threshold, SettingsVersion: config.Version, Matches: []moderation.SemanticMatch{}}
	digest, err := source.Digest(ctx)
	if err != nil {
		return report, err
	}
	report.Digest = digest
	index := semantic.Index{DB: s.DB, Space: semantic.VectorSpace{
		Model: source.Model, Digest: digest, Preprocessing: preprocessing}}
	current, err := scanSnapshot(s.DB.QueryRowContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+" WHERE v.id=?", job.input.VersionID))
	if err != nil {
		return report, err
	}
	rows, err := s.DB.QueryContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+`
		JOIN moderation_anchors a ON a.version_id=v.id AND a.trusted=1 AND a.policy_version=?
		WHERE t.current_version_id=v.id AND t.status IN ('PUBLISHED','COMPLETED') AND v.id<>?`, s.Policy.Version, current.version)
	if err != nil {
		return report, err
	}
	anchors, err := collect(rows, scanSnapshot)
	if err != nil {
		return report, err
	}
	missing := []referenceSnapshot{current}
	for _, anchor := range anchors {
		var exists bool
		err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM task_embeddings
			WHERE version_id=? AND model=? AND digest=? AND preprocessing=? AND text_hash=?)`,
			anchor.version, index.Space.Model, index.Space.Digest, index.Space.Preprocessing, hashBytes(canonical(anchor))).Scan(&exists)
		if err != nil {
			return report, err
		}
		if !exists {
			missing = append(missing, anchor)
		}
	}
	texts := make([]string, 0, len(missing))
	for _, ref := range missing {
		texts = append(texts, canonical(ref))
	}
	vectors, err := source.Embed(ctx, texts)
	if err != nil {
		return report, err
	}
	for n, ref := range missing {
		if err := index.Put(ctx, ref.version, sha256.Sum256([]byte(texts[n])), vectors[n]); err != nil {
			return report, err
		}
	}
	results, err := index.TrustedNearest(ctx, current.version, vectors[0], settings.TopK, s.Policy.Version)
	if err != nil {
		return report, err
	}
	report.Status = "SEARCHED"
	byVersion := make(map[int64]referenceSnapshot, len(anchors))
	for _, anchor := range anchors {
		byVersion[anchor.version] = anchor
	}
	for _, result := range results {
		anchor, ok := byVersion[result.VersionID]
		if !ok {
			continue
		}
		changed := differences(current, anchor)
		match := moderation.SemanticMatch{VersionID: anchor.version, Title: anchor.title, WorkTypes: anchor.workTypes, Score: result.Score, ChangedFields: changed,
			Eligible: len(changed) == 0 && s.Policy.SemanticAllows(current.category, job.input.Method, current.points)}
		report.Matches = append(report.Matches, match)
	}
	return report, nil
}

func hashBytes(text string) []byte {
	hash := sha256.Sum256([]byte(text))
	return hash[:]
}

func (s Store) publishFromReference(ctx context.Context, job reviewJob, report *moderation.SemanticReview) (bool, error) {
	published := false
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		config, err := readReviewConfig(ctx, tx)
		if err != nil {
			return err
		}
		if config.Version != report.SettingsVersion {
			return nil
		}
		settings := config.Effective(job.input.Category)
		var acquired bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM verification_jobs j
			JOIN tasks t ON t.current_version_id=j.version_id WHERE j.id=? AND j.status='RUNNING'
			AND j.claim_token=? AND j.lease_until>? AND t.status='VERIFYING')`,
			job.id, job.token, s.Now().Unix()).Scan(&acquired)
		if err != nil || !acquired {
			return err
		}
		current, err := scanSnapshot(tx.QueryRowContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+" WHERE v.id=?", job.input.VersionID))
		if err != nil {
			return err
		}
		if current.end <= s.Now().Unix() || !s.Policy.SemanticAllows(current.category, job.input.Method, current.points) {
			return nil
		}
		task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.current_version_id=?", current.version))
		if err != nil {
			return err
		}
		block, err := s.submissionDecision(ctx, tx, task, current.organization)
		if err != nil || block != nil {
			return err
		}
		for _, match := range report.Matches {
			if !settings.Qualifies(match) {
				continue
			}
			anchor, err := scanSnapshot(tx.QueryRowContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+`
				JOIN moderation_anchors a ON a.version_id=v.id AND a.trusted=1 AND a.policy_version=?
				WHERE v.id=? AND t.current_version_id=v.id AND t.status IN ('PUBLISHED','COMPLETED')`,
				s.Policy.Version, match.VersionID))
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return err
			}
			if len(differences(current, anchor)) != 0 {
				continue
			}
			result := *report
			result.SelectedVersionID = match.VersionID
			if err := s.commitSemanticDecision(ctx, tx, job, result, settings); err != nil {
				return err
			}
			published = true
			return nil
		}
		return nil
	})
	return published, err
}

func (s Store) commitSemanticDecision(ctx context.Context, tx *sql.Tx, job reviewJob, report moderation.SemanticReview, settings moderation.Settings) error {
	const reason = "Условия совпадают с доверенным образцом, порог семантического сходства пройден"
	evidence, err := json.Marshal(report)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,outcome,source,reason,evidence_json,
		policy_version,settings_version,audit_pending,created_at) VALUES (?,'PUBLISHED','SEMANTIC',?,?,?,?,?,?)`,
		job.input.VersionID, reason, string(evidence), s.Policy.Version, report.SettingsVersion,
		s.Policy.AuditSample(job.input.VersionID, settings.AuditRate), s.Now().Unix())
	if err != nil {
		return err
	}
	result, err := json.Marshal(moderation.ReviewResult{Semantic: &report, Agents: []moderation.SpecialistResult{}})
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE verification_jobs SET status='DONE',model=?,result_json=?,lease_until=NULL,claim_token=NULL WHERE id=?`,
		report.Model, string(result), job.id)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, "UPDATE tasks SET status='PUBLISHED' WHERE current_version_id=?", job.input.VersionID); err != nil {
		return err
	}
	return s.taskDecisionNotification(ctx, tx, job.input.VersionID, "PUBLISHED")
}
