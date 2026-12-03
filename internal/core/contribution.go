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

type MonthlyContribution struct {
	Month     string `json:"month"`
	Completed int64  `json:"completed"`
	XP        int64  `json:"xp"`
}

type Contribution struct {
	Balance      int64                  `json:"balance"`
	Earned       int64                  `json:"earned"`
	Spent        int64                  `json:"spent"`
	Completed    int64                  `json:"completed"`
	Rewards      int64                  `json:"rewards"`
	TimeSeconds  int64                  `json:"time_seconds"`
	XP           int64                  `json:"xp"`
	Categories   []CategoryContribution `json:"categories"`
	Months       []MonthlyContribution  `json:"months"`
	Level        ContributionLevel      `json:"level"`
	Achievements []Achievement          `json:"achievements"`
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
		if err != nil {
			return err
		}
		for _, category := range stats.Categories {
			stats.Completed += category.Completed
			stats.TimeSeconds += category.TimeSeconds
			stats.XP += category.XP
		}
		stats.Months, err = monthlyContribution(ctx, tx, resident, s.Now().Unix())
		return err
	})
	if err == nil {
		stats.setProgression()
	}
	return stats, err
}

func monthlyContribution(ctx context.Context, tx *sql.Tx, resident, now int64) ([]MonthlyContribution, error) {
	rows, err := tx.QueryContext(ctx, `WITH RECURSIVE months(month,step) AS (
		SELECT date(?,'unixepoch','+3 hours','start of month'),1
		UNION ALL SELECT date(month,'-1 month'),step+1 FROM months WHERE step<6
	), activity AS (
		SELECT date(pt.created_at,'unixepoch','+3 hours','start of month') AS month,COUNT(*) AS completed,SUM(pt.delta) AS xp
		FROM point_transactions pt JOIN participations p ON p.id=pt.participation_id AND p.status='REWARDED'
		WHERE pt.resident_id=? AND pt.delta>0
		  AND pt.created_at>=unixepoch((SELECT MIN(month) FROM months),'-3 hours') AND pt.created_at<=?
		GROUP BY 1
	) SELECT substr(m.month,1,7),COALESCE(a.completed,0),COALESCE(a.xp,0)
		FROM months m LEFT JOIN activity a ON a.month=m.month ORDER BY m.month`, now, resident, now)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (month MonthlyContribution, err error) {
		err = row.Scan(&month.Month, &month.Completed, &month.XP)
		return month, err
	})
}
