package core

import "context"

type DistrictContribution struct {
	Code         string `json:"code"`
	Name         string `json:"name"`
	XP           int64  `json:"xp"`
	Completed    int64  `json:"completed"`
	Participants int64  `json:"participants"`
	TimeSeconds  int64  `json:"time_seconds"`
}

func (s Store) Districts(ctx context.Context) ([]DistrictContribution, error) {
	rows, err := s.DB.QueryContext(ctx, `WITH activity AS (
		SELECT v.district_code,SUM(pt.delta) AS xp,COUNT(*) AS completed,
			COUNT(DISTINCT p.resident_id) AS participants,COALESCE(SUM(at.seconds),0) AS seconds
		FROM point_transactions pt JOIN participations p ON p.id=pt.participation_id AND p.status='REWARDED'
		JOIN task_versions v ON v.id=p.version_id
		LEFT JOIN confirmed_participation_time at ON at.participation_id=p.id
		WHERE pt.delta>0 AND v.district_code IS NOT NULL GROUP BY v.district_code
	) SELECT d.code,d.name,COALESCE(a.xp,0),COALESCE(a.completed,0),COALESCE(a.participants,0),COALESCE(a.seconds,0)
		FROM city_districts d LEFT JOIN activity a ON a.district_code=d.code
		ORDER BY COALESCE(a.xp,0) DESC,d.name ASC`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (district DistrictContribution, err error) {
		err = row.Scan(&district.Code, &district.Name, &district.XP, &district.Completed, &district.Participants, &district.TimeSeconds)
		return district, err
	})
}
