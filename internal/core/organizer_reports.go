package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/qcrg-test/yabloko/internal/reportverify"
)

type OrganizerReportCard struct {
	ID                  int64  `json:"report_id"`
	TaskID              int64  `json:"task_id"`
	TaskTitle           string `json:"task_title"`
	ResidentName        string `json:"resident_name"`
	Status              string `json:"status"`
	ReviewResult        string `json:"review_result,omitempty"`
	SubmittedAt         int64  `json:"report_at"`
	Preview             string `json:"preview,omitempty"`
	VerificationStatus  string `json:"report_verification_status,omitempty"`
	VerificationOutcome string `json:"report_verification_outcome,omitempty"`
	AgentRecommendation string `json:"agent_recommendation,omitempty"`
	AutomaticDecision   bool   `json:"automatic_decision,omitempty"`
}

func currentReportResult(p Participation) string {
	if len(p.ReviewHistory) > 0 && p.ReportID != 0 && p.ReviewHistory[0].ReportID == p.ReportID {
		return p.ReviewHistory[0].Action
	}
	return ""
}

// A recommendation exists only after a completed attempt with at least one valid agent finding.
const reportRecommendationSQL = `COALESCE((SELECT CASE WHEN count(*)=0 THEN '' WHEN min(recommendation)=max(recommendation)
		AND count(*)=json_array_length(j.result_json,'$.agents') THEN min(recommendation) ELSE 'manual_review' END
		FROM (SELECT json_extract(value,'$.recommendation') AS recommendation FROM json_each(j.result_json,'$.agents')
			WHERE j.status='DONE' AND json_extract(j.result_json,'$.decision.outcome') IS NOT NULL
			AND json_extract(value,'$.status')='COMPLETE' AND json_extract(value,'$.recommendation') IN ('approve','reject','manual_review'))),'')`

func (s Store) OrganizerReports(ctx context.Context, organizer int64) ([]OrganizerReportCard, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT e.id,t.id,v.title,u.name,COALESCE(x.kind,p.status),
		COALESCE((SELECT action FROM report_events WHERE participation_id=p.id AND action<>'SUBMITTED' AND id>e.id
			ORDER BY id DESC LIMIT 1),''),e.created_at,substr(e.body,1,181),COALESCE(j.status,''),
		COALESCE(json_extract(j.result_json,'$.decision.outcome'),''),`+reportRecommendationSQL+`,j.decision_event_id IS NOT NULL
		FROM participations p JOIN tasks t ON t.id=p.task_id JOIN task_versions v ON v.id=p.version_id
		JOIN users u ON u.id=p.resident_id
		JOIN report_events e ON e.id=(SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')
		LEFT JOIN participation_exits x ON x.participation_id=p.id
		LEFT JOIN report_verification_jobs j ON j.report_id=e.id
		WHERE t.organizer_id=? ORDER BY e.id DESC`, organizer)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (card OrganizerReportCard, err error) {
		err = row.Scan(&card.ID, &card.TaskID, &card.TaskTitle, &card.ResidentName, &card.Status, &card.ReviewResult,
			&card.SubmittedAt, &card.Preview, &card.VerificationStatus, &card.VerificationOutcome,
			&card.AgentRecommendation, &card.AutomaticDecision)
		preview := []rune(strings.Join(strings.Fields(card.Preview), " "))
		if len(preview) > 180 {
			preview = append(preview[:179], '…')
		}
		card.Preview = string(preview)
		return card, err
	})
}

type OrganizerSurveyAnswer struct {
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

type OrganizerReport struct {
	Participation
	TaskStatus string                  `json:"task_status"`
	Conditions string                  `json:"conditions"`
	Step       *Step                   `json:"step,omitempty"`
	Settings   *reportverify.Settings  `json:"settings,omitempty"`
	Answers    []OrganizerSurveyAnswer `json:"survey_answers,omitempty"`
}

func (s Store) OrganizerReport(ctx context.Context, organizer, reportID int64) (detail OrganizerReport, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		p, err := scanParticipation(tx.QueryRowContext(ctx, participationQuery+`
			WHERE t.organizer_id=? AND (SELECT MAX(id) FROM report_events WHERE participation_id=p.id AND action='SUBMITTED')=?`,
			organizer, reportID))
		if err != nil {
			return err
		}
		p.ReviewResult = currentReportResult(p)
		detail.Participation = p
		var methods, config, stepID string
		if err := tx.QueryRowContext(ctx, `SELECT t.status,v.description,v.verification_json,v.report_verification_json,COALESCE(e.report_step_id,'')
			FROM tasks t JOIN task_versions v ON v.task_id=t.id JOIN report_events e ON e.id=?
			WHERE t.id=? AND v.id=?`, reportID, p.TaskID, p.VersionID).
			Scan(&detail.TaskStatus, &detail.Conditions, &methods, &config, &stepID); err != nil {
			return err
		}
		var settings reportverify.Settings
		if err := json.Unmarshal([]byte(config), &settings); err != nil {
			return err
		}
		if settings.Enabled {
			detail.Settings = &settings
		}
		steps, err := parseSteps(methods)
		if err != nil {
			return err
		}
		for _, step := range steps {
			if step.ID == stepID || (stepID == "" && detail.Step == nil && (step.Type == "report" || step.Type == "photo" || step.Type == "manual")) {
				detail.Step = &step
			}
			if step.Type != "survey" {
				continue
			}
			var raw string
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE((SELECT evidence_json FROM verification_results
				WHERE participation_id=? AND step_id=?),'{}')`, p.ID, step.ID).Scan(&raw); err != nil {
				return err
			}
			var answers map[string]string
			if err := json.Unmarshal([]byte(raw), &answers); err != nil {
				return err
			}
			for _, question := range step.Questions {
				for _, option := range question.Options {
					if answers[question.ID] == option.ID {
						detail.Answers = append(detail.Answers, OrganizerSurveyAnswer{Question: question.Text, Answer: option.Text})
						break
					}
				}
			}
		}
		return nil
	})
	return detail, err
}
