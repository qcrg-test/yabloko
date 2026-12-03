package storage

import (
	"context"
	"database/sql"
)

func SeedDemo(ctx context.Context, db *sql.DB) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, query := range []string{
		`INSERT INTO users(id,name,role,organization) VALUES
		(1,'Житель','resident',''),(2,'Организатор','organizer','Городские инициативы'),
		(3,'Модератор','moderator','') ON CONFLICT(id) DO NOTHING`,
		`INSERT INTO rewards(id,name,price) VALUES (1,'Билет на городскую экскурсию',25) ON CONFLICT(id) DO NOTHING`,
		`INSERT INTO reward_codes(id,reward_id,code) VALUES (1,1,'KAZAN-DEMO-001') ON CONFLICT(id) DO NOTHING`,
	} {
		if _, err := tx.ExecContext(ctx, query); err != nil {
			return err
		}
	}
	if err := linkDemoOrganizations(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}
