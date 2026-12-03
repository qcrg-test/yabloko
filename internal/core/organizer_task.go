package core

import (
	"context"
	"database/sql"
)

type OrganizerTaskDecision struct {
	Revision  int64  `json:"revision"`
	Outcome   string `json:"outcome"`
	Reason    string `json:"reason,omitempty"`
	CreatedAt int64  `json:"created_at"`
}

type OrganizerTaskDetail struct {
	Task                  Task                    `json:"task"`
	History               []OrganizerTaskDecision `json:"history"`
	ConfirmedParticipants int64                   `json:"confirmed_participants"`
}

func (s Store) OrganizerTask(ctx context.Context, organizer, taskID int64) (detail OrganizerTaskDetail, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		detail.Task, err = scanTask(tx.QueryRowContext(ctx, taskQuery+" WHERE t.id=? AND t.organizer_id=?", taskID, organizer))
		if err != nil {
			return err
		}
		if detail.Task.Status == "COMPLETED" {
			if err := tx.QueryRowContext(ctx, "SELECT "+confirmedImpactParticipants+" FROM tasks t WHERE t.id=?", taskID).Scan(&detail.ConfirmedParticipants); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT v.revision,d.outcome,d.reason,d.created_at
			FROM moderation_decisions d JOIN task_versions v ON v.id=d.version_id
			WHERE v.task_id=? ORDER BY d.id DESC`, taskID)
		if err != nil {
			return err
		}
		detail.History, err = collect(rows, func(row scanner) (OrganizerTaskDecision, error) {
			var decision OrganizerTaskDecision
			err := row.Scan(&decision.Revision, &decision.Outcome, &decision.Reason, &decision.CreatedAt)
			return decision, err
		})
		return err
	})
	return detail, err
}
