package core

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"image"
	"io"
	"slices"
	"strings"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

func (s Store) reportSnapshot(ctx context.Context, job reportJob, vision bool) (snapshot reportverify.Snapshot, err error) {
	snapshot.ReportID = job.ReportID
	var title, description, category, rawSteps, rawSettings, workJSON, stepID string
	var starts, ends int64
	err = s.DB.QueryRowContext(ctx, `SELECT v.title,v.description,v.category,v.verification_json,v.report_verification_json,`+workTypeJSON+`,
		r.body,r.report_step_id,v.starts_at,v.ends_at FROM report_events r
		JOIN participations p ON p.id=r.participation_id JOIN tasks t ON t.id=p.task_id
		JOIN task_versions v ON v.id=p.version_id
		WHERE r.id=? AND p.id=? AND p.version_id=? AND t.current_version_id=?
		AND t.status='PUBLISHED' AND p.status='PENDING_REVIEW' AND t.current_version_id=p.version_id
		AND NOT EXISTS (SELECT 1 FROM participation_exits WHERE participation_id=p.id)
		AND r.id=(SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')`,
		job.ReportID, job.ParticipationID, job.VersionID, job.EventVersionID).Scan(
		&title, &description, &category, &rawSteps, &rawSettings, &workJSON, &snapshot.Body, &stepID, &starts, &ends)
	if err != nil {
		return snapshot, err
	}
	var works []WorkType
	if err := json.Unmarshal([]byte(workJSON), &works); err != nil {
		return snapshot, err
	}
	if err := json.Unmarshal([]byte(rawSettings), &snapshot.Settings); err != nil {
		return snapshot, err
	}
	if !snapshot.Settings.Normalize() || !snapshot.Settings.Enabled {
		return snapshot, ErrInvalid
	}
	steps, err := parseSteps(rawSteps)
	if err != nil {
		return snapshot, err
	}
	index := slices.IndexFunc(steps, func(step Step) bool { return step.ID == stepID })
	if index < 0 {
		return snapshot, ErrInvalid
	}
	step := steps[index]
	snapshot.Step = step.Type
	names := make([]string, 0, len(works))
	for _, work := range works {
		names = append(names, work.Name)
	}
	snapshot.Requirements = map[string]any{
		"title": title, "description": description, "category": category, "work_types": names,
		"methods": steps, "active_method": step.Type, "starts_at": starts, "ends_at": ends,
	}
	snapshot.RequiresVisual = step.PhotoRequired
	hasPhotoStep := slices.ContainsFunc(steps, func(other Step) bool { return other.Type == "photo" })
	hasTextStep := slices.ContainsFunc(steps, func(other Step) bool { return other.Type == "report" })
	for i, criterion := range snapshot.Settings.Criteria {
		check := reportverify.Check{Criterion: i + 1, State: "manual"}
		switch criterion.Kind {
		case "visual":
			if step.Type == "photo" || step.PhotoRequired || !hasPhotoStep {
				check.State = "visual"
				snapshot.RequiresVisual = true
			} else {
				check.State = "other_step"
			}
		case "text":
			if step.Type == "photo" && hasTextStep {
				check.State = "other_step"
			}
		case "exact_text":
			if step.Type == "report" {
				check.Evidence, check.State = "report", "fail"
				if strings.Contains(foldReport(snapshot.Body), foldReport(criterion.Value)) {
					check.State = "pass"
				}
			} else if step.Type == "photo" && hasTextStep {
				check.State = "other_step"
			}
		}
		snapshot.Objective = append(snapshot.Objective, check)
	}

	if step.Type == "photo" {
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE((
			SELECT e.body FROM report_events e JOIN verification_results v ON v.participation_id=e.participation_id AND v.step_id=e.report_step_id
			WHERE e.participation_id=? AND e.action='SUBMITTED' AND e.id<? AND e.body<>''
			ORDER BY e.id DESC LIMIT 1
		),'')`, job.ParticipationID, job.ReportID).Scan(&snapshot.ConfirmedText); err != nil {
			return snapshot, err
		}
	}

	snapshot.TextDuplicate, snapshot.PhotoDuplicate, err = reportDuplicates(ctx, s.DB, job, snapshot.Body)
	if err != nil {
		return snapshot, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT r.body,r.created_at,(SELECT COUNT(*) FROM report_attachments WHERE report_id=r.id)
		FROM report_events r WHERE r.participation_id=? AND r.action='SUBMITTED'
		AND r.report_step_id=? AND r.id<? ORDER BY r.id DESC LIMIT 3`, job.ParticipationID, stepID, job.ReportID)
	if err != nil {
		return snapshot, err
	}
	snapshot.History, err = collect(rows, func(row scanner) (submission reportverify.Submission, err error) {
		err = row.Scan(&submission.Body, &submission.SubmittedAt, &submission.Photos)
		return submission, err
	})
	if err != nil {
		return snapshot, err
	}
	snapshot.Survey = map[string]any{}
	for _, other := range steps {
		if other.Type != "survey" {
			continue
		}
		var raw string
		if err := s.DB.QueryRowContext(ctx, `SELECT COALESCE((SELECT evidence_json FROM verification_results
			WHERE participation_id=? AND step_id=?),'null')`, job.ParticipationID, other.ID).Scan(&raw); err != nil {
			return snapshot, err
		}
		if raw != "null" {
			snapshot.Survey[other.ID] = json.RawMessage(raw)
		}
	}
	err = s.loadReportAttachments(ctx, job, step, &snapshot, vision)
	return snapshot, err
}

func foldReport(body string) string {
	return strings.ToLower(strings.Join(strings.Fields(body), " "))
}

func reportDuplicates(ctx context.Context, db queryRower, job reportJob, body string) (text, photo bool, err error) {
	err = db.QueryRowContext(ctx, `SELECT
		(?<>'' AND EXISTS (SELECT 1 FROM participations p JOIN report_events e ON e.participation_id=p.id
			WHERE p.task_id=current.task_id AND p.id<>current.id AND e.action='SUBMITTED'
			AND civic_lower(trim(e.body))=civic_lower(trim(?)))),
		EXISTS (SELECT 1 FROM report_attachments r JOIN attachments a ON a.id=r.attachment_id
			JOIN attachments b ON b.content_hash=a.content_hash
			JOIN participations p ON p.id=b.participation_id JOIN report_attachments other ON other.attachment_id=b.id
			WHERE r.report_id=? AND p.task_id=current.task_id AND (
				p.id<>current.id OR (other.report_id=r.report_id AND other.attachment_id<>r.attachment_id)))
		FROM participations current WHERE current.id=?`, body, body, job.ReportID, job.ParticipationID).Scan(&text, &photo)
	return
}

func (s Store) loadReportAttachments(ctx context.Context, job reportJob, step Step, snapshot *reportverify.Snapshot, vision bool) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT a.id,a.storage_key,a.content_type,a.bytes,a.content_hash FROM report_attachments r
		JOIN attachments a ON a.id=r.attachment_id WHERE r.report_id=? AND a.participation_id=?
		ORDER BY a.id`, job.ReportID, job.ParticipationID)
	if err != nil {
		return err
	}
	type file struct {
		id        int64
		key, kind string
		size      int64
		hash      []byte
	}
	files, err := collect(rows, func(row scanner) (f file, err error) {
		err = row.Scan(&f.id, &f.key, &f.kind, &f.size, &f.hash)
		return f, err
	})
	if err != nil {
		return err
	}
	minimum, maximum := 0, 0
	switch step.Type {
	case "report":
		maximum = 5
		if step.PhotoRequired {
			minimum = 1
		}
	case "photo":
		maximum = step.PhotoMax
		if step.PhotoRequired || len(files) > 0 {
			minimum = step.PhotoMin
		}
	}
	snapshot.AttachmentsValid = len(files) >= minimum && len(files) <= min(5, maximum)
	if len(files) > 5 {
		return nil
	}
	for _, meta := range files {
		snapshot.Attachments = append(snapshot.Attachments, reportverify.Attachment{
			ID: meta.id, Type: meta.kind, Bytes: meta.size, Hash: hex.EncodeToString(meta.hash),
		})
		f, err := s.openPhoto(meta.key)
		if err != nil {
			snapshot.AttachmentsValid = false
			continue
		}
		raw, readErr := io.ReadAll(io.LimitReader(f, MaxPhotoBytes+1))
		f.Close()
		digest := sha256.Sum256(raw)
		cfg, format, formatErr := image.DecodeConfig(bytes.NewReader(raw))
		if readErr != nil || len(raw) > MaxPhotoBytes || int64(len(raw)) != meta.size ||
			!bytes.Equal(digest[:], meta.hash) || formatErr != nil || "image/"+format != meta.kind ||
			(format != "jpeg" && format != "png") || cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 4096 || cfg.Height > 4096 {
			snapshot.AttachmentsValid = false
			continue
		}
		if vision {
			prepared, err := prepareReportImage(raw, format)
			if err != nil {
				snapshot.AttachmentsValid = false
				continue
			}
			snapshot.Images = append(snapshot.Images, reportverify.Image{ID: meta.id, Type: "image/jpeg", Bytes: prepared})
		} else if _, _, err := image.Decode(bytes.NewReader(raw)); err != nil {
			snapshot.AttachmentsValid = false
		}
	}
	return nil
}
