package core

import (
	"context"
	"database/sql"
)

type RuleCheck struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Detail string `json:"detail"`
}

type DecisionRecord struct {
	Decision
	ID              int64    `json:"id"`
	VersionID       int64    `json:"version_id"`
	Revision        int64    `json:"revision"`
	CreatedAt       int64    `json:"created_at"`
	PolicyVersion   string   `json:"policy_version,omitempty"`
	SettingsVersion int64    `json:"settings_version,omitempty"`
	Actor           string   `json:"actor,omitempty"`
	Threshold       *float64 `json:"threshold,omitempty"`
}

func decisionHistory(ctx context.Context, tx *sql.Tx, taskID int64) ([]DecisionRecord, error) {
	rows, err := tx.QueryContext(ctx, `SELECT d.id,d.version_id,v.revision,d.outcome,d.source,d.reason,d.audit_pending,
		COALESCE(d.policy_version,''),COALESCE(d.settings_version,0),COALESCE(u.name,''),d.created_at,
		COALESCE(json_extract(d.evidence_json,'$.rule_id'),''),
		json_extract(d.evidence_json,'$.threshold')
		FROM moderation_decisions d JOIN task_versions v ON v.id=d.version_id
		LEFT JOIN users u ON u.id=d.actor_id WHERE v.task_id=? ORDER BY d.id DESC`, taskID)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (DecisionRecord, error) {
		var record DecisionRecord
		err := row.Scan(&record.ID, &record.VersionID, &record.Revision, &record.Outcome, &record.Source, &record.Reason,
			&record.AuditPending, &record.PolicyVersion, &record.SettingsVersion, &record.Actor, &record.CreatedAt,
			&record.RuleID, &record.Threshold)
		return record, err
	})
}
