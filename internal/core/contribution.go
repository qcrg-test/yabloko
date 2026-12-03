package core

import (
	"context"
	"database/sql"
)

type CategoryContribution struct {
	Category    string `json:"category"`
	Completed   int64  `json:"completed"`
	XP          int64  `json:"xp"`
	TimeSeconds int64  `json:"time_seconds"`
}

type Contribution struct {
	Balance     int64                  `json:"balance"`
	Earned      int64                  `json:"earned"`
	Spent       int64                  `json:"spent"`
	Completed   int64                  `json:"completed"`
	Rewards     int64                  `json:"rewards"`
	TimeSeconds int64                  `json:"time_seconds"`
	XP          int64                  `json:"xp"`
	Categories  []CategoryContribution `json:"categories"`
}

func (s Store) Contribution(ctx context.Context, resident int64) (stats Contribution, err error) {
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(delta),0),
			COALESCE(SUM(CASE WHEN delta>0 THEN delta END),0),
			COALESCE(SUM(CASE WHEN delta<0 THEN -delta END),0), COUNT(redemption_id)
			FROM point_transactions WHERE resident_id=?`, resident).
			Scan(&stats.Balance, &stats.Earned, &stats.Spent, &stats.Rewards); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT v.category, COUNT(*), SUM(pt.delta), COALESCE(SUM(at.seconds),0)
			FROM point_transactions pt JOIN participations p ON p.id=pt.participation_id AND p.status='REWARDED'
			JOIN task_versions v ON v.id=p.version_id
			LEFT JOIN confirmed_participation_time at ON at.participation_id=p.id
			WHERE pt.resident_id=? AND pt.delta>0
			GROUP BY v.category ORDER BY SUM(pt.delta) DESC,v.category ASC`, resident)
		if err != nil {
			return err
		}
		stats.Categories, err = collect(rows, func(row scanner) (category CategoryContribution, err error) {
			err = row.Scan(&category.Category, &category.Completed, &category.XP, &category.TimeSeconds)
			return category, err
		})
		for _, category := range stats.Categories {
			stats.Completed += category.Completed
			stats.TimeSeconds += category.TimeSeconds
			stats.XP += category.XP
		}
		return err
	})
	return stats, err
}
