package core

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/qcrg-test/yabloko/internal/moderation"
)

type queryRower interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func readReviewConfig(ctx context.Context, db queryRower) (moderation.Configuration, error) {
	var raw string
	var config moderation.Configuration
	err := db.QueryRowContext(ctx, "SELECT settings_json FROM moderation_config WHERE id=1").Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return moderation.Defaults(), nil
	}
	if err != nil {
		return config, err
	}
	err = json.Unmarshal([]byte(raw), &config)
	return config, err
}

func (s Store) ReviewConfig(ctx context.Context) (moderation.Configuration, error) {
	return readReviewConfig(ctx, s.DB)
}

func (s Store) SetReviewConfig(ctx context.Context, actor Account, next moderation.Configuration) (moderation.Configuration, error) {
	if !next.Global.Valid() || len(next.Categories) > 100 {
		return next, ErrInvalid
	}
	for category := range next.Categories {
		if !textValid(category, 80) || !next.Effective(category).Valid() {
			return next, ErrInvalid
		}
	}
	if next.Categories == nil {
		next.Categories = map[string]moderation.Overrides{}
	}
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		current, err := readReviewConfig(ctx, tx)
		if err != nil {
			return err
		}
		if next.Version != current.Version {
			return ErrConflict
		}
		next.Version++
		raw, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO moderation_config(id,version,settings_json)
			VALUES (1,?,?) ON CONFLICT(id) DO UPDATE SET version=excluded.version,settings_json=excluded.settings_json`,
			next.Version, string(raw)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_audit(actor_id,action,entity_id,details_json,created_at)
			VALUES (?,'SET_SETTINGS',?,?,?)`, actor.ID, next.Version, string(raw), s.Now().Unix())
		return err
	})
	return next, err
}

type ReferenceTrust struct {
	VersionID int64 `json:"version_id"`
	Trusted   bool  `json:"trusted"`
}

func (s Store) SetReferenceTrust(ctx context.Context, actor Account, taskID int64, trust ReferenceTrust) (ReferenceTrust, error) {
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		task, err := scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", taskID))
		if err != nil {
			return err
		}
		if task.VersionID != trust.VersionID || (task.Status != "PUBLISHED" && task.Status != "COMPLETED") ||
			task.Decision == nil || task.Decision.Source != "HUMAN" || task.Decision.Outcome != "PUBLISHED" {
			return ErrConflict
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_anchors(version_id,actor_id,policy_version,trusted,updated_at)
			VALUES (?,?,?,?,?) ON CONFLICT(version_id) DO UPDATE SET actor_id=excluded.actor_id,policy_version=excluded.policy_version,
			trusted=excluded.trusted,updated_at=excluded.updated_at`, trust.VersionID, actor.ID, s.Policy.Version, trust.Trusted, s.Now().Unix())
		if err != nil {
			return err
		}
		raw, err := json.Marshal(trust)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_audit(actor_id,action,entity_id,details_json,created_at)
			VALUES (?,'SET_REFERENCE_TRUST',?,?,?)`, actor.ID, trust.VersionID, string(raw), s.Now().Unix())
		return err
	})
	return trust, err
}

func (s Store) ConfirmAudit(ctx context.Context, actor Account, taskID, version int64, reason string) (Task, error) {
	var task Task
	if !textValid(reason, 2000) {
		return task, ErrInvalid
	}
	err := s.transaction(ctx, func(tx *sql.Tx) error {
		var err error
		task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=?", taskID))
		if err != nil {
			return err
		}
		if task.VersionID != version || (task.Status != "PUBLISHED" && task.Status != "COMPLETED") ||
			task.Decision == nil || !task.Decision.AuditPending {
			return ErrConflict
		}
		if _, err := tx.ExecContext(ctx, "UPDATE moderation_decisions SET audit_pending=0 WHERE version_id=?", version); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO moderation_decisions(version_id,actor_id,outcome,source,reason,policy_version,created_at)
			VALUES (?,?,'PUBLISHED','HUMAN',?,?,?)`, version, actor.ID, reason, s.Policy.Version, s.Now().Unix())
		if err != nil {
			return err
		}
		task.Decision = &Decision{Outcome: "PUBLISHED", Source: "HUMAN", Reason: reason}
		return nil
	})
	return task, err
}

type ModerationStats struct {
	PendingAudit         int `json:"pending_audit"`
	SemanticPublications int `json:"semantic_publications"`
}

func (s Store) ModerationStats(ctx context.Context) (ModerationStats, error) {
	var stats ModerationStats
	err := s.DB.QueryRowContext(ctx, `SELECT COALESCE(SUM(audit_pending),0),
		COUNT(CASE WHEN source='SEMANTIC' AND outcome='PUBLISHED' THEN 1 END) FROM moderation_decisions`).
		Scan(&stats.PendingAudit, &stats.SemanticPublications)
	return stats, err
}
