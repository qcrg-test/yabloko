package core

import (
	"context"
	"database/sql"
)

type Reward struct {
	ID    int64  `json:"id"`
	Name  string `json:"name"`
	Price int64  `json:"price"`
	Stock int    `json:"stock"`
}

type Redemption struct {
	ID        int64  `json:"id"`
	RewardID  int64  `json:"reward_id"`
	Price     int64  `json:"price"`
	Code      string `json:"code"`
	CreatedAt int64  `json:"created_at"`
}

const balanceQuery = "SELECT COALESCE(SUM(delta),0) FROM point_transactions WHERE resident_id=?"
const redemptionsQuery = `SELECT r.id,r.reward_id,r.price,c.code,r.created_at
	FROM redemptions r JOIN reward_codes c ON c.id=r.code_id`

func (s Store) Balance(ctx context.Context, resident int64) (int64, error) {
	var balance int64
	err := s.DB.QueryRowContext(ctx, balanceQuery, resident).Scan(&balance)
	return balance, err
}

func (s Store) Rewards(ctx context.Context) ([]Reward, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT r.id,r.name,r.price,COUNT(c.id)-COUNT(d.id)
		FROM rewards r LEFT JOIN reward_codes c ON c.reward_id=r.id
		LEFT JOIN redemptions d ON d.code_id=c.id GROUP BY r.id ORDER BY r.id`)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(row scanner) (Reward, error) {
		var reward Reward
		err := row.Scan(&reward.ID, &reward.Name, &reward.Price, &reward.Stock)
		return reward, err
	})
}

func scanRedemption(row scanner) (Redemption, error) {
	var r Redemption
	err := row.Scan(&r.ID, &r.RewardID, &r.Price, &r.Code, &r.CreatedAt)
	return r, missing(err)
}

func (s Store) Redemptions(ctx context.Context, resident int64) ([]Redemption, error) {
	rows, err := s.DB.QueryContext(ctx, redemptionsQuery+" WHERE r.resident_id=? ORDER BY r.id DESC", resident)
	if err != nil {
		return nil, err
	}
	return collect(rows, scanRedemption)
}

func (s Store) Redeem(ctx context.Context, resident, reward int64, key string) (r Redemption, err error) {
	if !textValid(key, 128) {
		return r, ErrInvalid
	}
	err = s.transaction(ctx, func(tx *sql.Tx) error {
		r, err = scanRedemption(tx.QueryRowContext(ctx, redemptionsQuery+" WHERE r.resident_id=? AND r.idempotency_key=?", resident, key))
		if err == nil && r.RewardID != reward {
			return ErrConflict
		}
		if err != ErrMissing {
			return err
		}
		r = Redemption{RewardID: reward, CreatedAt: s.Now().Unix()}
		if err := tx.QueryRowContext(ctx, "SELECT price FROM rewards WHERE id=?", reward).Scan(&r.Price); err != nil {
			return missing(err)
		}
		var balance, code int64
		if err := tx.QueryRowContext(ctx, balanceQuery, resident).Scan(&balance); err != nil {
			return err
		}
		if balance < r.Price {
			return ErrConflict
		}
		err := tx.QueryRowContext(ctx, `SELECT id,code FROM reward_codes c WHERE reward_id=?
			AND NOT EXISTS (SELECT 1 FROM redemptions WHERE code_id=c.id) ORDER BY id LIMIT 1`, reward).Scan(&code, &r.Code)
		if err == sql.ErrNoRows {
			return ErrConflict
		}
		if err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `INSERT INTO redemptions(resident_id,reward_id,code_id,idempotency_key,price,created_at)
			VALUES (?,?,?,?,?,?) RETURNING id`, resident, reward, code, key, r.Price, r.CreatedAt).Scan(&r.ID)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO point_transactions(resident_id,delta,redemption_id,created_at)
			VALUES (?,?,?,?)`, resident, -r.Price, r.ID, r.CreatedAt)
		return err
	})
	return r, err
}
