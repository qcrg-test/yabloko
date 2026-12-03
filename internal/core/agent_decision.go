package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/qcrg-test/yabloko/internal/moderation"
)

func (s Store) commitAgentDecision(ctx context.Context, tx *sql.Tx, job reviewJob, result *moderation.ReviewResult) (string, error) {
	const human = "HUMAN_REVIEW"
	if len(result.Agents) == 0 {
		result.RouteReason = "Агентная проверка не выполнялась. Семантических данных недостаточно для публикации."
		return human, nil
	}
	config, err := readReviewConfig(ctx, tx)
	if err != nil {
		return human, err
	}
	if config.Version != job.settingsVersion {
		result.RouteReason = "Настройки изменились во время проверки."
		return human, nil
	}
	settings := config.Effective(job.input.Category)
	if !settings.AgentApproveEnabled && !settings.AgentRejectEnabled {
		result.RouteReason = "Автосогласование и автоотклонение по рекомендациям агентов выключены."
		return human, nil
	}
	current, err := scanSnapshot(tx.QueryRowContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+" WHERE v.id=?", job.input.VersionID))
	if err != nil {
		return human, err
	}
	outcome, reason, anchorID, threshold := human, "", int64(0), 0.0
	result.RouteReason = "Рекомендации агентов, подтверждение инструментами или оценки не удовлетворяют условиям автоматического решения."
	prohibited := s.Policy.ProhibitedCategory(current.category)
	if prohibited {
		result.RouteReason = "Политика запрещает публикацию в этой категории. Условия автоматического отклонения не выполнены."
	} else if !settings.AgentApproveEnabled {
		result.RouteReason = "Автосогласование по рекомендациям агентов выключено. Применимого правила автоотклонения нет."
	} else if current.end <= s.Now().Unix() || !s.Policy.SemanticAllows(current.category, job.input.Method, current.points) {
		result.RouteReason = "Срок или параметры задания не удовлетворяют политике автосогласования."
	} else if result.Semantic == nil || result.Semantic.Status != "SEARCHED" || result.Semantic.SettingsVersion != config.Version {
		result.RouteReason = "Для автосогласования требуется актуальный результат поиска по доверенным образцам."
	}
	if prohibited && settings.AgentRejectEnabled &&
		result.Corroborates(current.version, "REJECT", moderation.ProhibitedCategoryRule, settings.AgentRejectThreshold) {
		outcome, reason, threshold = "REJECTED", "Категория запрещена демонстрационной политикой, два специалиста подтвердили правило", settings.AgentRejectThreshold
	}
	if !prohibited && settings.AgentApproveEnabled && current.end > s.Now().Unix() &&
		s.Policy.SemanticAllows(current.category, job.input.Method, current.points) &&
		result.Semantic != nil && result.Semantic.Status == "SEARCHED" && result.Semantic.SettingsVersion == config.Version &&
		result.Corroborates(current.version, "APPROVE", "", settings.AgentApproveThreshold) {
		task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.current_version_id=?", current.version))
		if err != nil {
			return human, err
		}
		block, err := s.submissionDecision(ctx, tx, task, current.organization)
		if err != nil {
			return human, err
		}
		if block == nil {
			anchorID, err = s.validAgentAnchor(ctx, tx, current, result.Semantic.Matches)
			if err != nil {
				return human, err
			}
			if anchorID != 0 {
				outcome, reason, threshold = "PUBLISHED", "Два специалиста подтвердили условия доверенного образца", settings.AgentApproveThreshold
			} else {
				result.RouteReason = "Не найден совместимый доверенный образец."
			}
		} else {
			result.RouteReason = block.Reason
		}
	}
	if outcome == human {
		return human, nil
	}
	result.RouteReason = ""
	var ruleID string
	if outcome == "REJECTED" {
		ruleID = moderation.ProhibitedCategoryRule
	}
	evidence, err := json.Marshal(struct {
		moderation.ReviewResult
		AnchorID  int64   `json:"anchor_id,omitempty"`
		RuleID    string  `json:"rule_id,omitempty"`
		Threshold float64 `json:"threshold"`
	}{*result, anchorID, ruleID, threshold})
	if err != nil {
		return human, err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,outcome,source,reason,evidence_json,
		policy_version,settings_version,audit_pending,created_at) VALUES (?,?,'AGENT',?,?,?,?,?,?)`,
		current.version, outcome, reason, string(evidence), s.Policy.Version, config.Version,
		outcome == "PUBLISHED" && s.Policy.AuditSample(current.version, settings.AuditRate), s.Now().Unix())
	return outcome, err
}

func (s Store) validAgentAnchor(ctx context.Context, tx *sql.Tx, current referenceSnapshot, matches []moderation.SemanticMatch) (int64, error) {
	for _, match := range matches {
		if !match.Eligible {
			continue
		}
		anchor, err := scanSnapshot(tx.QueryRowContext(ctx, "SELECT "+snapshotColumns+" FROM "+snapshotTables+`
			JOIN moderation_anchors a ON a.version_id=v.id AND a.trusted=1 AND a.policy_version=?
			WHERE v.id=? AND t.current_version_id=v.id AND t.status IN ('PUBLISHED','COMPLETED')`,
			s.Policy.Version, match.VersionID))
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return 0, err
		}
		if len(differences(current, anchor)) == 0 {
			return anchor.version, nil
		}
	}
	return 0, nil
}
