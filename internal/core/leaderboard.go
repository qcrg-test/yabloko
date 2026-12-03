package core

import (
	"context"
	"database/sql"
	"time"
)

type LeaderboardProfile struct {
	Enabled   bool   `json:"enabled"`
	Pseudonym string `json:"pseudonym,omitempty"`
}

type LeaderboardEntry struct {
	Position  int64  `json:"position"`
	Pseudonym string `json:"pseudonym"`
	XP        int64  `json:"xp"`
}

type Leaderboard struct {
	Period  string             `json:"period"`
	Entries []LeaderboardEntry `json:"entries"`
	Profile LeaderboardProfile `json:"profile"`
	XP      int64              `json:"xp"`
	Place   *int64             `json:"place,omitempty"`
}

func (s Store) SetLeaderboardProfile(ctx context.Context, resident int64, enabled bool) (profile LeaderboardProfile, err error) {
	if enabled {
		err = s.DB.QueryRowContext(ctx, `INSERT INTO leaderboard_profiles(resident_id,pseudonym,enabled)
			VALUES (?, 'Волонтёр ' || upper(hex(randomblob(6))),1)
			ON CONFLICT(resident_id) DO UPDATE SET enabled=1 RETURNING enabled,pseudonym`, resident).
			Scan(&profile.Enabled, &profile.Pseudonym)
		return profile, err
	}
	_, err = s.DB.ExecContext(ctx, "UPDATE leaderboard_profiles SET enabled=0 WHERE resident_id=?", resident)
	return profile, err
}

// Ranking uses positive credits for confirmed participations and separates the
// viewer's hypothetical position from the public result set.
func (s Store) Leaderboard(ctx context.Context, resident int64, period string) (board Leaderboard, err error) {
	board.Period = period
	var since int64
	switch period {
	case "all":
	case "month":
		kazan := time.FixedZone("MSK", 3*60*60)
		now := s.Now().In(kazan)
		since = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, kazan).Unix()
	default:
		return board, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		const scores = `WITH scores AS (
			SELECT pt.resident_id, SUM(pt.delta) AS xp
			FROM point_transactions pt JOIN participations p ON p.id=pt.participation_id AND p.status='REWARDED'
			WHERE pt.delta>0 AND pt.created_at>=? GROUP BY pt.resident_id
		), public_scores AS (
			SELECT s.resident_id,s.xp,l.pseudonym FROM scores s
			JOIN leaderboard_profiles l ON l.resident_id=s.resident_id AND l.enabled=1
		) `
		rows, err := tx.QueryContext(ctx, scores+`SELECT ROW_NUMBER() OVER (ORDER BY xp DESC,resident_id),
			pseudonym,xp FROM public_scores ORDER BY xp DESC,resident_id LIMIT 10`, since)
		if err != nil {
			return err
		}
		board.Entries, err = collect(rows, func(row scanner) (entry LeaderboardEntry, err error) {
			err = row.Scan(&entry.Position, &entry.Pseudonym, &entry.XP)
			return entry, err
		})
		if err != nil {
			return err
		}
		return tx.QueryRowContext(ctx, scores+`SELECT COALESCE(l.enabled,0),
			CASE WHEN l.enabled=1 THEN l.pseudonym ELSE '' END, COALESCE(s.xp,0),
			CASE WHEN s.xp IS NOT NULL THEN 1 + (SELECT COUNT(*) FROM public_scores r
				WHERE r.xp>s.xp OR (r.xp=s.xp AND r.resident_id<s.resident_id)) END
			FROM users u LEFT JOIN scores s ON s.resident_id=u.id
			LEFT JOIN leaderboard_profiles l ON l.resident_id=u.id WHERE u.id=?`, since, resident).
			Scan(&board.Profile.Enabled, &board.Profile.Pseudonym, &board.XP, &board.Place)
	})
	return board, err
}
