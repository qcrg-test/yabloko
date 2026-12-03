package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/reportverify"
)

var (
	ErrInvalid  = errors.New("invalid request")
	ErrMissing  = errors.New("resource not found")
	ErrConflict = errors.New("operation conflicts with current state")
)

type Store struct {
	DB            *sql.DB
	Now           func() time.Time
	Policy        moderation.Policy
	ReviewEnabled bool
	ReportPolicy  reportverify.Policy
	UploadDir     string
	QRSecret      []byte
}

type Account struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Role         string `json:"role"`
	Organization string `json:"organization"`
	District     string `json:"district,omitempty"`
}

// OrganizationNameSQL resolves the current organization for the user aliased as u.
const OrganizationNameSQL = "COALESCE((SELECT name FROM organizations WHERE id=u.organization_id),u.organization)"

type Option struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

type Question struct {
	ID      string   `json:"id"`
	Text    string   `json:"text"`
	Options []Option `json:"options"`
}

type Step struct {
	ID                string     `json:"id"`
	Type              string     `json:"type"`
	Questions         []Question `json:"questions,omitempty"`
	PhotoMin          int        `json:"photo_min,omitempty"`
	PhotoMax          int        `json:"photo_max,omitempty"`
	PhotoRequirements string     `json:"photo_requirements,omitempty"`
	PhotoRequired     bool       `json:"photo_required,omitempty"`
	MinimumSeconds    int64      `json:"minimum_seconds,omitempty"`
}

type TaskInput struct {
	ReportVerification *reportverify.Settings `json:"report_verification,omitempty"`
	Customer           string                 `json:"customer,omitempty"`
	ExpectedMinutes    int64                  `json:"expected_minutes,omitempty"`
	Title              string                 `json:"title"`
	Description        string                 `json:"description"`
	Category           string                 `json:"category"`
	Points             int64                  `json:"points"`
	Capacity           int64                  `json:"capacity"`
	WorkTypeIDs        []int64                `json:"work_type_ids,omitempty"`
	StartsAt           int64                  `json:"starts_at"`
	EndsAt             int64                  `json:"ends_at"`
	Schedule           string                 `json:"schedule"`
	ReportDueAt        int64                  `json:"report_due_at,omitempty"`
	Location           string                 `json:"location"`
	District           string                 `json:"district,omitempty"`
	Steps              []Step                 `json:"steps"`
}

type Decision struct {
	Outcome      string `json:"outcome"`
	Source       string `json:"source"`
	Reason       string `json:"reason"`
	AuditPending bool   `json:"audit_pending,omitempty"`
	RuleID       string `json:"rule_id,omitempty"`
}

type Task struct {
	TaskInput
	Occupied              int64      `json:"occupied"`
	Free                  *int64     `json:"free,omitempty"`
	WorkTypes             []WorkType `json:"work_types,omitempty"`
	ID                    int64      `json:"id"`
	VersionID             int64      `json:"version_id"`
	Revision              int        `json:"revision"`
	OrganizerID           int64      `json:"organizer_id"`
	Status                string     `json:"status"`
	Decision              *Decision  `json:"decision,omitempty"`
	ReferenceTrusted      bool       `json:"reference_trusted,omitempty"`
	ReviewStatus          string     `json:"review_status,omitempty"`
	ReviewStage           string     `json:"review_stage,omitempty"`
	OrganizerName         string     `json:"organizer_name,omitempty"`
	OrganizerPerson       string     `json:"organizer_person,omitempty"`
	OrganizerOrganization string     `json:"organizer_organization,omitempty"`
	Similarity            *float64   `json:"similarity,omitempty"`
	RiskVerdict           string     `json:"risk_verdict,omitempty"`
	ImpactPublished       bool       `json:"impact_published,omitempty"`
	ResultPostID          int64      `json:"result_post_id,omitempty"`
	ResultsPublishedAt    int64      `json:"results_published_at,omitempty"`
}

type scanner interface {
	Scan(...any) error
}

func missing(err error) error {
	if errors.Is(err, sql.ErrNoRows) {
		return ErrMissing
	}
	return err
}

func (s Store) transaction(ctx context.Context, apply func(*sql.Tx) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

func collect[T any](rows *sql.Rows, scan func(scanner) (T, error)) ([]T, error) {
	defer rows.Close()
	result := make([]T, 0)
	for rows.Next() {
		value, err := scan(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, value)
	}
	return result, rows.Err()
}

func textValid(value string, max int) bool {
	return strings.TrimSpace(value) != "" && len(value) <= max
}

func uniqueID(seen map[string]bool, id string) bool {
	if !textValid(id, 64) || seen[id] {
		return false
	}
	seen[id] = true
	return true
}

func validateTask(input TaskInput) bool {
	if !textValid(input.Title, 300) || !textValid(input.Description, 5000) ||
		!textValid(input.Category, 80) || !textValid(input.Location, 300) ||
		utf8.RuneCountInString(input.Customer) > 300 || input.ExpectedMinutes < 0 ||
		(input.ExpectedMinutes > 0 && input.Schedule != "untimed") || input.Capacity < 0 || input.Points < 1 || input.Points > 10000 || !validSchedule(input.StartsAt, input.EndsAt, input.Schedule, input.ReportDueAt) ||
		len(input.Steps) == 0 || len(input.Steps) > 4 {
		return false
	}
	ids, types := map[string]bool{}, map[string]bool{}
	for _, step := range input.Steps {
		if !uniqueID(ids, step.ID) || !uniqueID(types, step.Type) || !validStep(step) {
			return false
		}
	}
	return true
}

func validStep(step Step) bool {
	if step.MinimumSeconds != 0 {
		return false
	}
	if step.Type != "photo" && (step.PhotoMin != 0 || step.PhotoMax != 0 || step.PhotoRequirements != "") {
		return false
	}
	switch step.Type {
	case "report":
		return len(step.Questions) == 0 && !step.PhotoRequired
	case "manual":
		return len(step.Questions) == 0 && !step.PhotoRequired
	case "photo":
		return len(step.Questions) == 0 && step.PhotoMax >= 1 && step.PhotoMax <= 5 &&
			step.PhotoMin >= 0 && step.PhotoMin <= step.PhotoMax &&
			(!step.PhotoRequired || step.PhotoMin > 0) && len(step.PhotoRequirements) <= 2000
	case "survey":
		if step.PhotoRequired || step.MinimumSeconds != 0 || len(step.Questions) < 1 || len(step.Questions) > 20 {
			return false
		}
	default:
		return false
	}
	questions := map[string]bool{}
	for _, question := range step.Questions {
		if !uniqueID(questions, question.ID) || !textValid(question.Text, 1000) ||
			len(question.Options) < 2 || len(question.Options) > 20 {
			return false
		}
		options := map[string]bool{}
		for _, option := range question.Options {
			if !uniqueID(options, option.ID) || !textValid(option.Text, 500) {
				return false
			}
		}
	}
	return true
}

func parseSteps(raw string) ([]Step, error) {
	var steps []Step
	err := json.Unmarshal([]byte(raw), &steps)
	return steps, err
}
