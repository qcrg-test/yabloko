package moderation

import (
	"context"
	"fmt"
	"slices"
)

type ReviewInput struct {
	VersionID       int64
	Title           string
	Customer        string
	ExpectedMinutes int64
	WorkTypes       []string
	Description     string
	Category        string
	Location        string
	Points          int64
	MaxPoints       int64
	PolicyVersion   string
	Method          string
	ProhibitedRule  string
}

type ToolEvent struct {
	Tool       string `json:"tool"`
	EvidenceID string `json:"evidence_id"`
}

type SpecialistResult struct {
	DurationMS *int64      `json:"duration_ms,omitempty"`
	Name       string      `json:"name"`
	Status     string      `json:"status"`
	Score      *float64    `json:"score,omitempty"`
	RuleID     string      `json:"rule_id,omitempty"`
	Verdict    string      `json:"verdict,omitempty"`
	EvidenceID string      `json:"evidence_id,omitempty"`
	Summary    string      `json:"summary,omitempty"`
	Events     []ToolEvent `json:"events"`
}

type AutomationSnapshot struct {
	SettingsVersion  int64   `json:"settings_version"`
	ApproveEnabled   bool    `json:"approve_enabled"`
	ApproveThreshold float64 `json:"approve_threshold"`
	RejectEnabled    bool    `json:"reject_enabled"`
	RejectThreshold  float64 `json:"reject_threshold"`
}

type ReviewResult struct {
	Model       string              `json:"model"`
	Agents      []SpecialistResult  `json:"agents"`
	Semantic    *SemanticReview     `json:"semantic,omitempty"`
	Automation  *AutomationSnapshot `json:"automation,omitempty"`
	RouteReason string              `json:"route_reason,omitempty"`
}

type Reviewer interface {
	Review(context.Context, ReviewInput) (ReviewResult, error)
}

// Corroborates checks independent, tool-grounded recommendations at the
// configured threshold. A claimed strength is never a calibrated probability.
func (r ReviewResult) Corroborates(version int64, verdict, ruleID string, threshold float64) bool {
	expected := map[string]ToolEvent{
		"policy": {Tool: "read_policy_snapshot", EvidenceID: fmt.Sprintf("policy:%d#points", version)},
		"risk":   {Tool: "read_task_snapshot", EvidenceID: fmt.Sprintf("task_version:%d#conditions", version)},
	}
	if len(r.Agents) != len(expected) || !unit(threshold) {
		return false
	}
	for _, agent := range r.Agents {
		event, ok := expected[agent.Name]
		if !ok || agent.Status != "COMPLETE" || agent.Verdict != verdict || agent.RuleID != ruleID ||
			agent.Score == nil || !unit(*agent.Score) || *agent.Score < threshold ||
			agent.EvidenceID != event.EvidenceID || !slices.Contains(agent.Events, event) {
			return false
		}
		delete(expected, agent.Name)
	}
	return len(expected) == 0
}
