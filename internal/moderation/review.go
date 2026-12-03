package moderation

import "context"

type ReviewInput struct {
	VersionID     int64
	Title         string
	Description   string
	Category      string
	Location      string
	Points        int64
	MaxPoints     int64
	PolicyVersion string
	Method        string
}

type ToolEvent struct {
	Tool       string `json:"tool"`
	EvidenceID string `json:"evidence_id"`
}

type SpecialistResult struct {
	Name       string      `json:"name"`
	Status     string      `json:"status"`
	Verdict    string      `json:"verdict,omitempty"`
	EvidenceID string      `json:"evidence_id,omitempty"`
	Summary    string      `json:"summary,omitempty"`
	Events     []ToolEvent `json:"events"`
}

type ReviewResult struct {
	Model  string             `json:"model"`
	Agents []SpecialistResult `json:"agents"`
}

type Reviewer interface {
	Review(context.Context, ReviewInput) (ReviewResult, error)
}
