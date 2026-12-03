package moderation

import (
	_ "embed"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

//go:embed moderation.v1.yaml
var demoPolicy []byte

type Policy struct {
	Version              string   `yaml:"version"`
	MaxPoints            int64    `yaml:"max_points"`
	SemanticCategories   []string `yaml:"semantic_categories"`
	ProhibitedCategories []string `yaml:"prohibited_categories"`
	HardRejectCategories []string `yaml:"hard_reject_categories"`
}

type Decision struct {
	Outcome  string
	Reason   string
	Evidence any
}

func DemoPolicy() (Policy, error) {
	var policy Policy
	if err := yaml.Unmarshal(demoPolicy, &policy); err != nil {
		return policy, err
	}
	if policy.Version == "" || policy.MaxPoints < 1 {
		return policy, fmt.Errorf("invalid moderation policy")
	}
	return policy, nil
}

// CheckPoints returns an editable finding grounded in the submitted revision.
func (p Policy) CheckPoints(points int64) *Decision {
	if points <= p.MaxPoints {
		return nil
	}
	return &Decision{
		Outcome:  "CHANGES_REQUESTED",
		Reason:   fmt.Sprintf("Демонстрационная политика допускает до %d баллов за задание", p.MaxPoints),
		Evidence: map[string]any{"rule_id": "DEMO_POINTS_CAP", "points": points, "max_points": p.MaxPoints},
	}
}

func (p Policy) Duplicate(reference int64) *Decision {
	return &Decision{
		Outcome:  "CHANGES_REQUESTED",
		Reason:   "В этой организации уже есть активная заявка с тем же названием, местом и временем начала",
		Evidence: map[string]any{"rule_id": "DEMO_DUPLICATE_EVENT", "matching_version_id": reference},
	}
}

const ProhibitedCategoryRule = "DEMO_PROHIBITED_CATEGORY"

func (p Policy) HardCategoryDecision(category string) *Decision {
	if !slices.Contains(p.HardRejectCategories, category) {
		return nil
	}
	return &Decision{
		Outcome: "REJECTED", Reason: "Демонстрационная политика запрещает сбор персональных данных",
		Evidence: map[string]any{"rule_id": "DEMO_PERSONAL_DATA_CATEGORY", "category": category},
	}
}

func (p Policy) ProhibitedCategory(category string) bool {
	return slices.Contains(p.ProhibitedCategories, category) || slices.Contains(p.HardRejectCategories, category)
}
