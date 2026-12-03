package core

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"strconv"
	"time"
)

type Notification struct {
	ID        int64  `json:"id"`
	TaskID    int64  `json:"task_id"`
	Kind      string `json:"kind"`
	Title     string `json:"title"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"created_at"`
	Read      bool   `json:"read"`
}

type Inbox struct {
	Items      []Notification `json:"items"`
	Unread     int64          `json:"unread"`
	NextBefore int64          `json:"next_before,omitempty"`
}

func (s Store) notification(ctx context.Context, tx *sql.Tx, p Participation, kind, key, title, body string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO resident_notifications
		(resident_id,task_id,kind,event_key,title,body,created_at)
		VALUES (?,?,?,?,?,?,?) ON CONFLICT(resident_id,kind,event_key) DO NOTHING`,
		p.ResidentID, p.TaskID, kind, key, title, body, s.Now().Unix())
	return err
}

func (s Store) taskNotifications(ctx context.Context, tx *sql.Tx, taskID int64, kind, key, title, body string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO resident_notifications
		(resident_id,task_id,kind,event_key,title,body,created_at)
		SELECT resident_id,task_id,?,?,?,?,? FROM participations WHERE task_id=?
		ON CONFLICT(resident_id,kind,event_key) DO NOTHING`, kind, key, title, body, s.Now().Unix(), taskID)
	return err
}

func (s Store) taskDecisionNotification(ctx context.Context, tx *sql.Tx, version int64, status string) error {
	title := map[string]string{
		"PUBLISHED":         "Заявка принята",
		"REJECTED":          "Заявка отклонена. Её можно исправить",
		"CHANGES_REQUESTED": "Заявка требует изменений",
	}[status]
	if title == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO resident_notifications(resident_id,task_id,kind,event_key,title,body,created_at)
		SELECT t.organizer_id,t.id,'APPLICATION_'||?,CAST(v.id AS TEXT),?,
			v.title||COALESCE((SELECT CASE WHEN trim(d.reason)<>'' THEN char(10)||d.reason ELSE '' END
				FROM moderation_decisions d WHERE d.version_id=v.id AND d.outcome=? ORDER BY d.id DESC LIMIT 1),''),
			?
		FROM task_versions v JOIN tasks t ON t.id=v.task_id WHERE v.id=?
		ON CONFLICT(resident_id,kind,event_key) DO NOTHING`, status, title, status, s.Now().Unix(), version)
	return err
}

func (s Store) reviewNotification(ctx context.Context, tx *sql.Tx, p Participation, eventID int64, event, reason string, automatic bool) error {
	kind, title := "", ""
	switch event {
	case "APPROVED":
		kind, title = "REPORT_APPROVED", "Организатор подтвердил выполнение"
		if automatic {
			title = "Отчёт принят автоматически"
		}
	case "CHANGES_REQUESTED":
		kind, title = "REPORT_RETURNED", "Отчёт возвращён на доработку"
	case "REJECTED":
		kind, title = "REPORT_REJECTED", "Отчёт отклонён. Его можно исправить"
		if automatic {
			title = "Отчёт отклонён автоматически. Его можно исправить"
		}
	}
	if kind == "" {
		return nil
	}
	return s.notification(ctx, tx, p, kind, strconv.FormatInt(eventID, 10), title, reason)
}

func (s Store) CreateReminders(ctx context.Context) error {
	now := s.Now().Unix()
	_, err := s.DB.ExecContext(ctx, `INSERT INTO resident_notifications
		(resident_id,task_id,kind,event_key,title,body,created_at)
		SELECT p.resident_id,t.id,'REMINDER',t.id||':'||v.starts_at,'Скоро мероприятие',
			'Напоминаем о задании «'||v.title||'». Проверьте время и место в карточке.',?
		FROM participations p JOIN tasks t ON t.id=p.task_id JOIN task_versions v ON v.id=t.current_version_id
		WHERE t.status='PUBLISHED' AND p.status IN ('IN_PROGRESS','CHANGES_REQUESTED')
			AND v.starts_at>? AND v.starts_at<=?
			AND NOT EXISTS (SELECT 1 FROM participation_exits x WHERE x.participation_id=p.id)
		ON CONFLICT(resident_id,kind,event_key) DO NOTHING`, now, now, now+86400)
	return err
}

func (s Store) RunReminders(ctx context.Context) {
	ticker := time.NewTicker(time.Minute)
	defer ticker.Stop()
	for {
		if err := s.CreateReminders(ctx); err != nil && ctx.Err() == nil {
			slog.Error("create resident reminders", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (s Store) Inbox(ctx context.Context, resident, before int64) (inbox Inbox, err error) {
	const pageSize = 25
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM resident_notifications
			WHERE resident_id=? AND read_at IS NULL`, resident).Scan(&inbox.Unread); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT id,task_id,kind,title,body,created_at,read_at IS NOT NULL
			FROM resident_notifications WHERE resident_id=? AND (?=0 OR id<?) ORDER BY id DESC LIMIT ?`,
			resident, before, before, pageSize+1)
		if err != nil {
			return err
		}
		inbox.Items, err = collect(rows, func(row scanner) (item Notification, err error) {
			err = row.Scan(&item.ID, &item.TaskID, &item.Kind, &item.Title, &item.Body, &item.CreatedAt, &item.Read)
			return item, err
		})
		if len(inbox.Items) > pageSize {
			inbox.Items = inbox.Items[:pageSize]
			inbox.NextBefore = inbox.Items[pageSize-1].ID
		}
		return err
	})
	return inbox, err
}

func (s Store) ReadNotifications(ctx context.Context, resident, id int64) error {
	result, err := s.DB.ExecContext(ctx, `UPDATE resident_notifications
		SET read_at=COALESCE(read_at,?) WHERE resident_id=? AND (?=0 OR id=?)`,
		s.Now().Unix(), resident, id, id)
	if err != nil || id == 0 {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return ErrMissing
	}
	return err
}

func pointsMessage(points int64) string {
	return fmt.Sprintf("Начислено баллов: %d.", points)
}
