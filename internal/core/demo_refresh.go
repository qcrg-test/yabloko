package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"strconv"
	"strings"
	"time"

	"github.com/qcrg-test/yabloko/internal/reportverify"
	"github.com/qcrg-test/yabloko/internal/semantic"
)

const preparedDemo = "codex_demo"
const refreshKey = "demo-refresh-v1:"
const refreshTaskKey = "DEMO_REFRESH_V1_"
const refreshReportKey = "demo-refresh-v1:report-"

var demoResidents = [...]int64{1, 7, 8, 9, 10, 11, 12, 13, 14, 15}
var kazanTime = time.FixedZone("Казань", 3*60*60)

type demoRefresh struct {
	store       Store
	realTime    time.Time
	date        time.Time
	assets      fs.FS
	publicPhoto func(string) (fs.File, error)
}

type demoAttachment struct {
	name string
	hash string
}

type demoReport struct {
	body                                        string
	photos                                      []string
	reportSummary, evidenceSummary, riskSummary string
	contradiction                               string
	action                                      string
}

type demoObservation struct {
	content, interpretation string
	matches                 string
}

// RefreshDemo is an offline command on an already seeded database. No server
// path can choose its authored conclusions for a submitted user report.
func (s Store) RefreshDemo(ctx context.Context, assets fs.FS, embedder *semantic.Ollama, publicPhoto func(string) (fs.File, error)) error {
	var ready bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM demo_seed_runs WHERE key='community-v1')`).Scan(&ready); err != nil {
		return err
	}
	if !ready {
		return errors.New("refresh requires the seeded demonstration database")
	}
	var knownAccounts int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM users u WHERE
		(u.id=1 AND u.role='resident') OR (u.id=2 AND u.role='organizer') OR (u.id=3 AND u.role='moderator')
		OR (EXISTS(SELECT 1 FROM demo_community_accounts d WHERE d.user_id=u.id) AND (
		(u.id BETWEEN 7 AND 15 AND u.role='resident') OR (u.id IN (4,5) AND u.role='organizer') OR (u.id=6 AND u.role='moderator')))`).Scan(&knownAccounts); err != nil {
		return err
	}
	if knownAccounts != 15 {
		return errors.New("refresh requires the original demonstration accounts at their seeded IDs")
	}
	var running bool
	if err := s.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM report_verification_jobs WHERE status='RUNNING' AND COALESCE(claim_token,'') NOT GLOB 'offline-demo-*')
		OR EXISTS(SELECT 1 FROM verification_jobs WHERE status='RUNNING' AND COALESCE(claim_token,'') NOT GLOB 'offline-demo-*')`).Scan(&running); err != nil {
		return err
	}
	if running {
		return errors.New("a live verification is active; stop the app after the worker finishes")
	}
	// Resume only leases explicitly owned by this command after an interruption.
	if _, err := s.DB.ExecContext(ctx, `UPDATE verification_jobs SET status='QUEUED', attempts=0,
		active_stage=NULL, lease_until=NULL, claim_token=NULL
		WHERE status='RUNNING' AND claim_token GLOB 'offline-demo-*' AND version_id IN (
			SELECT t.current_version_id FROM tasks t JOIN moderation_audit a ON a.entity_id=t.id
			WHERE a.action GLOB 'DEMO_REFRESH_V1_MODERATION-*')`); err != nil {
		return err
	}
	r := demoRefresh{store: s, realTime: s.Now(), assets: assets, publicPhoto: publicPhoto}
	if err := r.setDate(ctx); err != nil {
		return err
	}
	if err := r.refreshReports(ctx); err != nil {
		return err
	}
	if err := r.refreshCommunity(ctx); err != nil {
		return err
	}
	return r.refreshModeration(ctx, embedder)
}

func (r *demoRefresh) setDate(ctx context.Context) error {
	return r.store.transaction(ctx, func(tx *sql.Tx) error {
		var marker string
		err := tx.QueryRowContext(ctx, `SELECT key FROM demo_seed_runs WHERE key LIKE ?`, refreshKey+"____-__-__").Scan(&marker)
		if errors.Is(err, sql.ErrNoRows) {
			marker = refreshKey + r.realTime.In(kazanTime).Format(time.DateOnly)
			_, err = tx.ExecContext(ctx, `INSERT INTO demo_seed_runs(key) VALUES (?)`, marker)
		}
		if err != nil {
			return err
		}
		r.date, err = time.ParseInLocation(time.DateOnly, strings.TrimPrefix(marker, refreshKey), kazanTime)
		return err
	})
}

func (r demoRefresh) at(day, hour int) time.Time {
	return r.date.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour)
}

func (r demoRefresh) clock(at time.Time) Store {
	store := r.store
	store.Now = func() time.Time { return at }
	return store
}

func demoOrganizer(ctx context.Context, s Store, id int64) (Account, error) {
	actor := Account{Role: "organizer", ID: id}
	err := s.DB.QueryRowContext(ctx, `SELECT `+OrganizationNameSQL+` FROM users u WHERE u.id=? AND u.role='organizer'
		AND (u.id=2 OR EXISTS(SELECT 1 FROM demo_community_accounts d WHERE d.user_id=u.id))`, id).Scan(&actor.Organization)
	return actor, err
}

func demoTask(ctx context.Context, s Store, key string, owner Account, input TaskInput) (Task, error) {
	marker := refreshTaskKey + key
	task, err := scanTask(s.DB.QueryRowContext(ctx, taskQuery+` JOIN moderation_audit a ON a.entity_id=t.id
		WHERE a.action=? AND t.organizer_id=?`, marker, owner.ID))
	if !errors.Is(err, ErrMissing) {
		return task, err
	}
	return s.saveTask(ctx, owner, 0, input, marker)
}

func publishDemoTask(ctx context.Context, s Store, key string, owner Account, input TaskInput, reason string) (Task, error) {
	s.ReviewEnabled = false
	task, err := demoTask(ctx, s, key, owner, input)
	if err != nil {
		return task, err
	}
	if task.Status == "DRAFT" {
		task, err = s.SubmitTask(ctx, owner, task.ID, task.VersionID)
		if err != nil {
			return task, err
		}
	}
	if task.Status == "SUBMITTED" {
		return s.DecideTask(ctx, Account{ID: 3, Role: "moderator"}, task.ID, task.VersionID, "approve", reason)
	}
	return task, nil
}

func (r demoRefresh) sendReport(ctx context.Context, s Store, task Task, resident int64, sample demoReport, resend bool) (Participation, []demoAttachment, error) {
	p, err := s.Enroll(ctx, resident, task.ID)
	if err != nil {
		return p, nil, err
	}
	files := make([]demoAttachment, 0, len(sample.photos))
	for _, name := range sample.photos {
		raw, err := fs.ReadFile(r.assets, name)
		if err != nil {
			return p, nil, err
		}
		canonical, _, err := cleanImage(bytes.NewReader(raw), MaxPhotoBytes)
		if err != nil {
			return p, nil, err
		}
		digest := sha256.Sum256(canonical)
		files = append(files, demoAttachment{name: name, hash: hex.EncodeToString(digest[:])})
	}
	if p.ReportID != 0 && !resend {
		return p, files, nil
	}
	var ids []int64
	for _, file := range files {
		raw, err := fs.ReadFile(r.assets, file.name)
		if err != nil {
			return p, nil, err
		}
		var id int64
		err = s.DB.QueryRowContext(ctx, `SELECT a.id FROM attachments a WHERE participation_id=?
			AND lower(hex(content_hash))=? AND NOT EXISTS(SELECT 1 FROM report_attachments x WHERE x.attachment_id=a.id)`,
			p.ID, file.hash).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			attachment, err := s.AddAttachment(ctx, resident, p.ID, bytes.NewReader(raw))
			if err != nil {
				return p, nil, err
			}
			id = attachment.ID
		} else if err != nil {
			return p, nil, err
		}
		ids = append(ids, id)
	}
	p, err = s.submitEvidence(ctx, resident, p.ID, "report", sample.body, ids, true)
	return p, files, err
}

func isPreparedDemoReport(ctx context.Context, store Store, reportID int64) (bool, error) {
	var prepared bool
	// Completed seals remain valid for the first refresh, which already
	// persisted provenance before atomic submission markers were introduced.
	err := store.DB.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM demo_seed_runs WHERE key=?)
		OR EXISTS(SELECT 1 FROM report_verification_jobs WHERE report_id=? AND status='DONE'
			AND json_extract(result_json,'$.origin')=?)`,
		fmt.Sprintf("%s%d", refreshReportKey, reportID), reportID, preparedDemo).Scan(&prepared)
	return prepared, err
}

func (r demoRefresh) assessReport(ctx context.Context, s Store, p Participation, sample demoReport, topic string, files []demoAttachment) error {
	prepared, err := isPreparedDemoReport(ctx, s, p.ReportID)
	if err != nil {
		return err
	}
	if !prepared {
		return ErrConflict
	}
	var job reportJob
	var status string
	err = s.DB.QueryRowContext(ctx, `SELECT j.report_id,j.participation_id,j.version_id,j.event_version_id,j.status
		FROM report_verification_jobs j JOIN participations p ON p.id=j.participation_id
		JOIN moderation_audit a ON a.entity_id=p.task_id AND a.action LIKE 'DEMO_REFRESH_V1_REPORT-%'
		WHERE j.report_id=? AND p.id=?`, p.ReportID, p.ID).
		Scan(&job.ReportID, &job.ParticipationID, &job.VersionID, &job.EventVersionID, &status)
	if err != nil || status == "DONE" {
		return err
	}
	token := fmt.Sprintf("offline-demo-%d", job.ReportID)
	if status == "RUNNING" {
		var existing string
		if err := s.DB.QueryRowContext(ctx, `SELECT claim_token FROM report_verification_jobs WHERE report_id=?`, job.ReportID).Scan(&existing); err != nil || existing != token {
			return fmt.Errorf("report %d has a live or unknown claim", job.ReportID)
		}
	} else if status != "QUEUED" {
		return fmt.Errorf("unexpected demo report state %s for %d", status, job.ReportID)
	}
	snapshot, err := s.reportSnapshot(ctx, job, true)
	if err != nil {
		return err
	}
	result, err := preparedReport(snapshot, sample, topic, files)
	if err != nil {
		return err
	}
	decision := reportverify.Decide(snapshot, result, s.ReportPolicy)
	if sample.action == "auto-approve" && decision.Outcome != "APPROVED" ||
		sample.action == "auto-reject" && decision.Outcome != "REJECTED" ||
		sample.action == "handoff" && decision.Outcome != "MANUAL" {
		return fmt.Errorf("report %d: configured policy yielded %s (%s) for %s", p.ReportID, decision.Outcome, decision.Reason, sample.action)
	}
	job.Attempt, job.Token = 1, token
	claim, err := s.DB.ExecContext(ctx, `UPDATE report_verification_jobs SET status='RUNNING',attempts=1,claim_token=?,lease_until=?
		WHERE report_id=? AND (status='QUEUED' OR (status='RUNNING' AND claim_token=?))`, job.Token, s.Now().Add(reportTimeout).Unix(), job.ReportID, job.Token)
	if err != nil {
		return err
	}
	if count, err := claim.RowsAffected(); err != nil || count != 1 {
		return ErrConflict
	}
	trace := ReportTrace{
		Status: "DONE", Origin: preparedDemo, Attempt: job.Attempt, Agents: result.Agents, Photos: result.Photos,
		Settings: &snapshot.Settings, Policy: &s.ReportPolicy, Checks: snapshot.Objective, Decision: &decision,
		Vision: len(snapshot.Images) > 0, VisualRequired: snapshot.RequiresVisual, AttachmentsValid: snapshot.AttachmentsValid,
		TextDuplicate: snapshot.TextDuplicate, PhotoDuplicate: snapshot.PhotoDuplicate,
	}
	return s.finishReport(ctx, job, snapshot, trace)
}

func preparedReport(snapshot reportverify.Snapshot, sample demoReport, topic string, files []demoAttachment) (reportverify.Result, error) {
	var result reportverify.Result
	if snapshot.Body != sample.body || len(files) != len(snapshot.Attachments) || len(files) != len(snapshot.Images) || !snapshot.AttachmentsValid {
		return result, errors.New("submitted evidence differs from the reviewed fixture")
	}
	for i, attachment := range snapshot.Attachments {
		if attachment.Hash != files[i].hash {
			return result, errors.New("attachment order or bytes differ from the reviewed fixture")
		}
	}
	var checked, fulfilled, unfulfilled []int
	for _, check := range snapshot.Objective {
		if check.State == "pass" || check.State == "fail" {
			checked = append(checked, check.Criterion)
			if check.State == "pass" {
				fulfilled = append(fulfilled, check.Criterion)
			} else {
				unfulfilled = append(unfulfilled, check.Criterion)
			}
		}
	}
	visual := snapshot.VisualCriteria()
	var matched bool
	for i, file := range files {
		observation, known := demoObservations[file.name]
		if !known {
			return result, fmt.Errorf("unreviewed fixture image %s", file.name)
		}
		ok := observation.matches == topic
		matched = matched || ok
		score := .46
		photo := reportverify.PhotoFinding{AttachmentID: snapshot.Attachments[i].ID, AnalysisStatus: "analyzed",
			Observed: observation.content, Explanation: observation.interpretation, Sufficient: &ok,
			Recommendation: "manual_review", Score: &score}
		if ok {
			score, photo.Recommendation, photo.Matched = .96, "approve", visual
		} else {
			photo.Unmatched = visual
		}
		if !photo.Valid(visual) {
			return result, fmt.Errorf("invalid photo finding %s", file.name)
		}
		result.Photos = append(result.Photos, photo)
	}
	// The three scoped reads below describe the actual snapshot checks performed above.
	// These records are deterministic evidence reads by the offline command.
	for _, agent := range snapshot.Agents() {
		recommendation, score := "approve", .96
		finding := reportverify.Finding{Agent: agent, Status: "COMPLETE", Checked: checked, Fulfilled: fulfilled,
			Unfulfilled: unfulfilled}
		tool := "demo_read_report"
		switch agent {
		case "report":
			finding.Summary = sample.reportSummary
		case "risk":
			tool = "demo_check_duplicates"
			finding.Summary = sample.riskSummary
			if snapshot.PhotoDuplicate || snapshot.TextDuplicate {
				finding.Contradictions = append(finding.Contradictions, "Проверка хеша или текста выявила совпадение с другой отправкой по этому заданию.")
			}
			if sample.contradiction != "" {
				finding.Contradictions = append(finding.Contradictions, sample.contradiction)
			}
		case "evidence":
			tool = "demo_check_files"
			finding.Summary = sample.evidenceSummary
			finding.Checked, finding.Fulfilled, finding.Unfulfilled = visual, nil, nil
			if matched {
				finding.Fulfilled = visual
			} else {
				finding.Unfulfilled = visual
				finding.Missing = []string{"В приложенных кадрах не видно объекта, указанного в визуальном критерии."}
			}
		}
		ref := "report"
		if agent == "evidence" {
			ref = "attachments"
		}
		finding.Evidence = []string{ref}
		finding.Calls = []reportverify.Call{{Tool: tool, Evidence: ref}}
		switch {
		case len(unfulfilled) > 0 && agent != "evidence":
			recommendation, score = "reject", .97
		case len(finding.Contradictions) > 0 || !matched && agent == "evidence":
			recommendation, score = "manual_review", .54
		}
		finding.Recommendation, finding.Score = recommendation, &score
		if !finding.Valid(len(snapshot.Settings.Criteria)) {
			return result, fmt.Errorf("invalid %s conclusion for report %d", agent, snapshot.ReportID)
		}
		result.Agents = append(result.Agents, finding)
	}
	return result, nil
}

func (r demoRefresh) publishPost(ctx context.Context, task Task, owner int64, description, gratitude string, metric ImpactMetric, asset string, offset int) error {
	var postID int64
	var storedDescription string
	var demo bool
	err := r.store.DB.QueryRowContext(ctx, `SELECT id,description,demo FROM impact_posts WHERE task_id=?`, task.ID).
		Scan(&postID, &storedDescription, &demo)
	if errors.Is(err, sql.ErrNoRows) {
		file, err := r.publicPhoto(asset)
		if err != nil {
			return err
		}
		defer file.Close()
		post, err := r.store.PublishImpact(ctx, owner, task.ID, ImpactInput{VersionID: task.VersionID, Description: description,
			Gratitude: gratitude, Metrics: []ImpactMetric{metric}}, []io.Reader{file})
		if err != nil {
			return err
		}
		postID, storedDescription = post.ID, description
	} else if err != nil {
		return err
	}
	if !demo {
		if storedDescription != description {
			return nil
		}
		if _, err := r.store.DB.ExecContext(ctx, `UPDATE impact_posts SET demo=1 WHERE id=? AND description=?`, postID, description); err != nil {
			return err
		}
	}
	for i := 0; i < 3+offset%4; i++ {
		if _, err := r.store.SetImpactReaction(ctx, demoResidents[(offset+i)%len(demoResidents)], postID, true); err != nil {
			return err
		}
	}
	return nil
}

func (r demoRefresh) refreshRewards(ctx context.Context) error {
	return r.store.transaction(ctx, func(tx *sql.Tx) error {
		for i, fixture := range []struct {
			name  string
			price int
			stock int
		}{
			{"Открытки городских художников", 12, 18}, {"Карта прогулок по Казани", 18, 12},
			{"Пакет семян для дворовой клумбы", 22, 5}, {"Место на книжной встрече", 30, 0},
			{"Билет в ботанический сад", 45, 6}, {"Прогулка с городским гидом", 60, 8},
			{"Мастер-класс по ремонту велосипеда", 85, 3}, {"Семейный абонемент в музей", 160, 4},
			{"Встреча в реставрационной мастерской", 240, 2},
		} {
			key := refreshKey + "reward-" + strconv.Itoa(i+1)
			result, err := tx.ExecContext(ctx, `INSERT INTO demo_seed_runs(key) VALUES (?) ON CONFLICT DO NOTHING`, key)
			if err != nil {
				return err
			}
			added, err := result.RowsAffected()
			if err != nil {
				return err
			}
			if added == 0 {
				continue
			}
			var id int64
			if err := tx.QueryRowContext(ctx, `INSERT INTO rewards(name,price) VALUES (?,?) RETURNING id`, fixture.name, fixture.price).Scan(&id); err != nil {
				return err
			}
			for n := 1; n <= fixture.stock; n++ {
				if _, err := tx.ExecContext(ctx, `INSERT INTO reward_codes(reward_id,code) VALUES (?,?)`, id, fmt.Sprintf("DEMO-GIFT-%02d-%02d", i+1, n)); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
