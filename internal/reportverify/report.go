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
	ID    int64  `json:"id"`
	Type  string `json:"type"`
	Bytes int64  `json:"bytes"`
	Hash  string `json:"sha256"`
}

type Image struct {
	ID    int64
	Type  string
	Bytes []byte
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
	ConfirmedText    string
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
	if s.Step == "report" || strings.TrimSpace(s.Body) != "" {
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
	DurationMS     int64    `json:"duration_ms,omitempty"`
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

type PhotoFinding struct {
	AttachmentID    int64    `json:"attachment_id"`
	AnalysisStatus  string   `json:"analysis_status"`
	Observed        string   `json:"observed_content"`
	Matched         []int    `json:"matched_criteria"`
	Unmatched       []int    `json:"unmatched_criteria"`
	Unverifiable    []int    `json:"unverifiable_criteria"`
	Inconsistencies []string `json:"inconsistencies"`
	Sufficient      *bool    `json:"evidence_sufficient"`
	Recommendation  string   `json:"recommendation"`
	Score           *float64 `json:"score"`
	Explanation     string   `json:"explanation"`
	DurationMS      int64    `json:"duration_ms,omitempty"`
}

func (s Snapshot) VisualCriteria() []int {
	var numbers []int
	for _, check := range s.Objective {
		if check.State == "visual" {
			numbers = append(numbers, check.Criterion)
		}
	}
	return numbers
}

func (f PhotoFinding) Valid(visual []int) bool {
	if (f.AnalysisStatus != "analyzed" && f.AnalysisStatus != "unusable") || f.Score == nil || !scoreInRange(*f.Score, 0) || f.Sufficient == nil ||
		!slices.Contains([]string{"approve", "reject", "manual_review"}, f.Recommendation) ||
		strings.TrimSpace(f.Observed) == "" || utf8.RuneCountInString(f.Observed) > 400 ||
		strings.TrimSpace(f.Explanation) == "" || utf8.RuneCountInString(f.Explanation) > 400 ||
		len(f.Inconsistencies) > 8 {
		return false
	}
	for _, issue := range f.Inconsistencies {
		if strings.TrimSpace(issue) == "" || utf8.RuneCountInString(issue) > 240 {
			return false
		}
	}
	seen := map[int]bool{}
	for _, group := range [][]int{f.Matched, f.Unmatched, f.Unverifiable} {
		for _, number := range group {
			if !slices.Contains(visual, number) || seen[number] {
				return false
			}
			seen[number] = true
		}
	}
	return len(seen) == len(visual) &&
		(f.AnalysisStatus != "unusable" || (f.Recommendation == "manual_review" && !*f.Sufficient && len(f.Matched) == 0)) &&
		(f.Recommendation != "approve" || (*f.Sufficient && len(f.Matched) > 0 && len(f.Inconsistencies) == 0))
}

type Result struct {
	Model  string         `json:"model,omitempty"`
	Agents []Finding      `json:"agents"`
	Photos []PhotoFinding `json:"photos,omitempty"`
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
		!s.AttachmentsValid || s.TextDuplicate || s.PhotoDuplicate || (s.Step != "report" && s.Step != "photo") {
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
	visual := s.VisualCriteria()
	if s.RequiresVisual || len(s.Attachments) > 0 {
		if len(visual) == 0 || len(s.Attachments) == 0 || !PhotosSupport(s.Attachments, result.Photos, visual, s.Settings.ApproveThreshold) {
			return Decision{Outcome: "MANUAL", Reason: "Фотографии не дали достаточного однозначного подтверждения"}
		}
	}
	approved := policy.AllowApprove
	var applicable []Check
	for i, check := range s.Objective {
		if check.Criterion != i+1 {
			return manual
		}
		if check.State != "other_step" {
			applicable = append(applicable, check)
		}
		approved = approved && (check.State == "other_step" || check.State == "visual" || (check.State == "pass" && check.Evidence != ""))
	}
	rejectedCriterion := 0
	if policy.AllowReject && s.Settings.AllowReject {
		for _, check := range applicable {
			if check.State != "fail" || check.Evidence == "" {
				continue
			}
			agreed := true
			for _, f := range result.Agents {
				if f.Agent == "evidence" {
					agreed = agreed && f.Recommendation == "approve" && len(f.Contradictions) == 0
					continue
				}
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
			len(f.Missing) == 0 && len(f.Contradictions) == 0
		for _, check := range applicable {
			if check.State == "visual" && f.Agent != "evidence" || check.State != "visual" && f.Agent == "evidence" {
				continue
			}
			approved = approved && slices.Contains(f.Fulfilled, check.Criterion) &&
				(check.State == "visual" || slices.Contains(f.Evidence, check.Evidence))
		}
	}
	if approved && len(applicable) > 0 {
		return Decision{Outcome: "APPROVED", Reason: "Отчёт автоматически принят по проверяемым критериям"}
	}
	if rejectedCriterion > 0 {
		return Decision{Outcome: "REJECTED", Criterion: rejectedCriterion, Reason: fmt.Sprintf(
			"Уточните отчёт. Критерий «%s»: в тексте отсутствует обязательная фраза «%s».",
			s.Settings.Criteria[rejectedCriterion-1].Text, s.Settings.Criteria[rejectedCriterion-1].Value)}
	}
	return manual
}

// PhotosSupport requires a complete one-to-one trace and combines criteria across photographs.
func PhotosSupport(attachments []Attachment, photos []PhotoFinding, visual []int, threshold float64) bool {
	if len(attachments) == 0 || len(attachments) != len(photos) {
		return false
	}
	seen := map[int64]bool{}
	covered := map[int]bool{}
	for _, photo := range photos {
		if photo.AttachmentID <= 0 || seen[photo.AttachmentID] || !slices.ContainsFunc(attachments, func(a Attachment) bool { return a.ID == photo.AttachmentID }) ||
			photo.AnalysisStatus != "analyzed" || !photo.Valid(visual) || len(photo.Inconsistencies) != 0 || photo.Recommendation == "reject" {
			return false
		}
		seen[photo.AttachmentID] = true
		if photo.Recommendation == "approve" && *photo.Sufficient && *photo.Score >= threshold {
			for _, id := range photo.Matched {
				covered[id] = true
			}
		}
	}
	for _, id := range visual {
		if !covered[id] {
			return false
		}
	}
	return true
}
