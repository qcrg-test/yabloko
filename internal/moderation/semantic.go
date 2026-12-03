package moderation

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
)

type Settings struct {
	AgentApproveEnabled   bool    `json:"agent_auto_approve_enabled"`
	AgentApproveThreshold float64 `json:"agent_approve_threshold"`
	AgentRejectEnabled    bool    `json:"agent_auto_reject_enabled"`
	AgentRejectThreshold  float64 `json:"agent_reject_threshold"`
	SemanticEnabled       bool    `json:"semantic_auto_enabled"`
	Threshold             float64 `json:"semantic_approve_threshold"`
	AuditRate             float64 `json:"post_approval_audit_rate"`
	TopK                  int     `json:"semantic_top_k"`
}

type Overrides struct {
	AgentApproveEnabled   *bool    `json:"agent_auto_approve_enabled,omitempty"`
	AgentApproveThreshold *float64 `json:"agent_approve_threshold,omitempty"`
	AgentRejectEnabled    *bool    `json:"agent_auto_reject_enabled,omitempty"`
	AgentRejectThreshold  *float64 `json:"agent_reject_threshold,omitempty"`
	SemanticEnabled       *bool    `json:"semantic_auto_enabled,omitempty"`
	Threshold             *float64 `json:"semantic_approve_threshold,omitempty"`
	AuditRate             *float64 `json:"post_approval_audit_rate,omitempty"`
	TopK                  *int     `json:"semantic_top_k,omitempty"`
}

type Configuration struct {
	Version    int64                `json:"version"`
	Global     Settings             `json:"global"`
	Categories map[string]Overrides `json:"categories"`
}

func Defaults() Configuration {
	return Configuration{Version: 1, Global: Settings{SemanticEnabled: true, Threshold: 0.92, AuditRate: 0.2, TopK: 5, AgentApproveThreshold: 0.90, AgentRejectThreshold: 0.95},
		Categories: map[string]Overrides{}}
}

func (c Configuration) Effective(category string) Settings {
	settings := c.Global
	override := c.Categories[category]
	if override.AgentApproveEnabled != nil {
		settings.AgentApproveEnabled = *override.AgentApproveEnabled
	}
	if override.AgentApproveThreshold != nil {
		settings.AgentApproveThreshold = *override.AgentApproveThreshold
	}
	if override.AgentRejectEnabled != nil {
		settings.AgentRejectEnabled = *override.AgentRejectEnabled
	}
	if override.AgentRejectThreshold != nil {
		settings.AgentRejectThreshold = *override.AgentRejectThreshold
	}
	if override.SemanticEnabled != nil {
		settings.SemanticEnabled = *override.SemanticEnabled
	}
	if override.Threshold != nil {
		settings.Threshold = *override.Threshold
	}
	if override.AuditRate != nil {
		settings.AuditRate = *override.AuditRate
	}
	if override.TopK != nil {
		settings.TopK = *override.TopK
	}
	return settings
}

func (s Settings) Valid() bool {
	return unit(s.AgentApproveThreshold) && unit(s.AgentRejectThreshold) && unit(s.Threshold) && unit(s.AuditRate) && s.TopK >= 1 && s.TopK <= 20
}

func unit(value float64) bool {
	return !math.IsNaN(value) && value >= 0 && value <= 1
}

type SemanticMatch struct {
	VersionID     int64    `json:"version_id"`
	Title         string   `json:"title"`
	WorkTypes     []string `json:"work_types,omitempty"`
	Score         float64  `json:"score"`
	ChangedFields []string `json:"changed_fields"`
	Eligible      bool     `json:"eligible"`
}

type SemanticReview struct {
	Status            string          `json:"status"`
	Model             string          `json:"model"`
	Digest            string          `json:"digest,omitempty"`
	Preprocessing     string          `json:"preprocessing,omitempty"`
	Threshold         float64         `json:"threshold"`
	SettingsVersion   int64           `json:"settings_version"`
	Matches           []SemanticMatch `json:"matches"`
	SelectedVersionID int64           `json:"selected_version_id,omitempty"`
}

func (p Policy) SemanticAllows(category, method string, points int64) bool {
	return slices.Contains(p.SemanticCategories, category) && (method == "report" || method == "survey") &&
		points > 0 && points <= p.MaxPoints
}

func (s Settings) Qualifies(match SemanticMatch) bool {
	return s.SemanticEnabled && match.Eligible && unit(match.Score) && match.Score >= s.Threshold
}

func (p Policy) AuditSample(version int64, rate float64) bool {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d:%s", version, p.Version)))
	fraction := float64(binary.BigEndian.Uint32(sum[:4])) / 4294967296.0
	return fraction < rate
}
