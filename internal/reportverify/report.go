package reportverify

import (
	"context"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

const ApproveFloor = 0.90
const RejectFloor = 0.95

type Criterion struct {
	Kind  string `json:"kind"` // text, exact_text, visual
	Text  string `json:"text"`
	Value string `json:"value,omitempty"` // literal phrase for exact_text
}

type Settings struct {
	Enabled          bool        `json:"enabled"`
	Mode             string      `json:"mode"`
	Criteria         []Criterion `json:"criteria"`
	ApproveThreshold float64     `json:"approve_threshold"`
	AllowReject      bool        `json:"allow_reject"`
	RejectThreshold  float64     `json:"reject_threshold"`
}

func (s *Settings) Normalize() bool {
	if s.Mode == "" {
		s.Mode = "recommend"
	}
	if s.ApproveThreshold == 0 {
		s.ApproveThreshold = ApproveFloor
	}
	if s.RejectThreshold == 0 {
		s.RejectThreshold = RejectFloor
	}
	if (s.Mode != "recommend" && s.Mode != "automatic") ||
		!scoreInRange(s.ApproveThreshold, ApproveFloor) || !scoreInRange(s.RejectThreshold, RejectFloor) ||
		len(s.Criteria) > 8 || (s.Enabled && len(s.Criteria) == 0) {
		return false
	}
	for i := range s.Criteria {
		c := &s.Criteria[i]
		c.Text, c.Value = strings.TrimSpace(c.Text), strings.TrimSpace(c.Value)
		if c.Text == "" || utf8.RuneCountInString(c.Text) > 300 ||
			!slices.Contains([]string{"text", "exact_text", "visual"}, c.Kind) ||
			(c.Kind == "exact_text" && (c.Value == "" || utf8.RuneCountInString(c.Value) > 120)) ||
			(c.Kind != "exact_text" && c.Value != "") {
			return false
		}
	}
	return true
}

func scoreInRange(value, floor float64) bool {
	return !math.IsNaN(value) && value >= floor && value <= 1
}

type Attachment struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Bytes int64  `json:"bytes"`
	Hash  string `json:"sha256"`
}

type Image struct {
	ID, Type string
	Bytes    []byte
}

type Submission struct {
	Body        string `json:"body"`
	SubmittedAt int64  `json:"submitted_at"`
	Photos      int    `json:"photos"`
}

type Snapshot struct {
	ReportID         int64
	Step             string
	Requirements     any
	Settings         Settings
	Body             string
	History          []Submission
	Survey           map[string]any
	Attachments      []Attachment
	Images           []Image
	TextDuplicate    bool
	PhotoDuplicate   bool
	AttachmentsValid bool
	RequiresVisual   bool
	Objective        []Check
}

type Check struct {
	Criterion int    `json:"criterion"`
	State     string `json:"state"`
	Evidence  string `json:"evidence,omitempty"`
}

func (s Snapshot) Agents() []string {
	var agents []string
	if s.Step == "report" || len(s.Survey) > 0 {
		agents = append(agents, "report")
	}
	agents = append(agents, "risk")
	if len(s.Attachments) > 0 || s.RequiresVisual {
		agents = append(agents, "evidence")
	}
	return agents
}

type Call struct {
	Tool     string `json:"tool"`
	Evidence string `json:"evidence"`
}

type Finding struct {
	Agent          string   `json:"agent"`
	Status         string   `json:"status"`
	Recommendation string   `json:"recommendation,omitempty"`
	Score          *float64 `json:"score,omitempty"`
	Checked        []int    `json:"checked,omitempty"`
	Fulfilled      []int    `json:"fulfilled,omitempty"`
	Unfulfilled    []int    `json:"unfulfilled,omitempty"`
	Missing        []string `json:"missing,omitempty"`
	Contradictions []string `json:"contradictions,omitempty"`
	Evidence       []string `json:"evidence,omitempty"`
	Summary        string   `json:"summary,omitempty"`
	Calls          []Call   `json:"calls"`
	DurationMS     int64    `json:"duration_ms"`
}

func (f Finding) Valid(criteria int) bool {
	if !slices.Contains([]string{"approve", "reject", "manual_review"}, f.Recommendation) ||
		f.Score == nil || !scoreInRange(*f.Score, 0) || strings.TrimSpace(f.Summary) == "" ||
		utf8.RuneCountInString(f.Summary) > 400 || len(f.Evidence) == 0 || len(f.Evidence) > 8 ||
		(len(f.Checked) == 0 && f.Recommendation != "manual_review") {
		return false
	}
	for _, values := range [][]int{f.Checked, f.Fulfilled, f.Unfulfilled} {
		seen := map[int]bool{}
		for _, value := range values {
			if value < 1 || value > criteria || seen[value] || !slices.Contains(f.Checked, value) {
				return false
			}
			seen[value] = true
		}
	}
	for _, value := range f.Fulfilled {
		if slices.Contains(f.Unfulfilled, value) {
			return false
		}
	}
	for _, ref := range f.Evidence {
		if !slices.ContainsFunc(f.Calls, func(call Call) bool { return call.Evidence == ref }) {
			return false
		}
	}
	for _, list := range [][]string{f.Missing, f.Contradictions} {
		if len(list) > 8 {
			return false
		}
		for _, item := range list {
			if utf8.RuneCountInString(item) > 240 {
				return false
			}
		}
	}
	return true
}

type Result struct {
	Model  string    `json:"model,omitempty"`
	Agents []Finding `json:"agents"`
}

type Reviewer interface {
	ReviewReport(context.Context, Snapshot) (Result, error)
	SupportsReportImages() bool
}

type Policy struct {
	AllowApprove bool `json:"allow_approve"`
	AllowReject  bool `json:"allow_reject"`
}

type Decision struct {
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason"`
	Criterion int    `json:"criterion,omitempty"`
}

func Decide(s Snapshot, result Result, policy Policy) Decision {
	manual := Decision{Outcome: "MANUAL", Reason: "Недостаточно однозначных доказательств для автоматического решения"}
	if !s.Settings.Enabled || s.Settings.Mode != "automatic" {
		return Decision{Outcome: "MANUAL", Reason: "Режим рекомендаций. Решение принимает организатор"}
	}
	if !scoreInRange(s.Settings.ApproveThreshold, ApproveFloor) || !scoreInRange(s.Settings.RejectThreshold, RejectFloor) ||
		!s.AttachmentsValid || s.TextDuplicate || s.PhotoDuplicate || s.Step != "report" || s.RequiresVisual || len(s.Attachments) != 0 {
		return Decision{Outcome: "MANUAL", Reason: "Доказательства требуют проверки организатором"}
	}
	required := s.Agents()
	if len(result.Agents) != len(required) {
		return manual
	}
	for _, agent := range required {
		if !slices.ContainsFunc(result.Agents, func(f Finding) bool {
			return f.Agent == agent && f.Status == "COMPLETE" && f.Valid(len(s.Settings.Criteria))
		}) {
			return manual
		}
	}
	if len(s.Objective) != len(s.Settings.Criteria) || len(s.Objective) == 0 {
		return manual
	}
	approved := policy.AllowApprove
	for i, check := range s.Objective {
		if check.Criterion != i+1 || check.State != "pass" || check.Evidence == "" {
			approved = false
		}
	}
	rejectedCriterion := 0
	if policy.AllowReject && s.Settings.AllowReject {
		for _, check := range s.Objective {
			if check.State != "fail" || check.Evidence == "" {
				continue
			}
			agreed := true
			for _, f := range result.Agents {
				agreed = agreed && f.Recommendation == "reject" && *f.Score >= s.Settings.RejectThreshold &&
					slices.Contains(f.Unfulfilled, check.Criterion) && slices.Contains(f.Evidence, check.Evidence)
			}
			if agreed {
				rejectedCriterion = check.Criterion
				break
			}
		}
	}
	for _, f := range result.Agents {
		approved = approved && f.Recommendation == "approve" && *f.Score >= s.Settings.ApproveThreshold &&
			len(f.Fulfilled) == len(s.Objective) && len(f.Missing) == 0 && len(f.Contradictions) == 0
		for _, check := range s.Objective {
			approved = approved && slices.Contains(f.Evidence, check.Evidence)
		}
	}
	if approved {
		return Decision{Outcome: "APPROVED", Reason: "Отчёт автоматически принят по проверяемым критериям"}
	}
	if rejectedCriterion > 0 {
		return Decision{Outcome: "REJECTED", Criterion: rejectedCriterion, Reason: fmt.Sprintf(
			"Уточните отчёт. Критерий «%s»: в тексте отсутствует обязательная фраза «%s».",
			s.Settings.Criteria[rejectedCriterion-1].Text, s.Settings.Criteria[rejectedCriterion-1].Value)}
	}
	return manual
}
