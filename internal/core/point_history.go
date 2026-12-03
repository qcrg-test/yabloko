package core

import "context"

type PointEntry struct {
	ID        int64  `json:"id"`
	Title     string `json:"title"`
	TaskID    int64  `json:"task_id,omitempty"`
	Delta     int64  `json:"delta"`
	CreatedAt int64  `json:"created_at"`
}

type PointHistory struct {
	Items      []PointEntry `json:"items"`
	NextBefore int64        `json:"next_before,omitempty"`
}

func (s Store) PointHistory(ctx context.Context, resident, before int64) (history PointHistory, err error) {
	const pageSize = 25
	rows, err := s.DB.QueryContext(ctx, `SELECT pt.id,COALESCE(v.title,reward.name,'Операция с баллами'),
		COALESCE(p.task_id,0),pt.delta,pt.created_at
		FROM point_transactions pt LEFT JOIN participations p ON p.id=pt.participation_id
		LEFT JOIN task_versions v ON v.id=p.version_id
		LEFT JOIN redemptions r ON r.id=pt.redemption_id LEFT JOIN rewards reward ON reward.id=r.reward_id
		WHERE pt.resident_id=? AND (?=0 OR pt.id<?) ORDER BY pt.id DESC LIMIT ?`, resident, before, before, pageSize+1)
	if err != nil {
		return history, err
	}
	history.Items, err = collect(rows, func(row scanner) (entry PointEntry, err error) {
		err = row.Scan(&entry.ID, &entry.Title, &entry.TaskID, &entry.Delta, &entry.CreatedAt)
		return entry, err
	})
	if len(history.Items) > pageSize {
		history.Items = history.Items[:pageSize]
		history.NextBefore = history.Items[pageSize-1].ID
	}
	return history, err
}
