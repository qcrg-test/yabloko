package storage

import (
	"context"
	"database/sql"
)

func linkDemoOrganizations(ctx context.Context, tx *sql.Tx) error {
	const organizers = `role='organizer' AND organization_id IS NULL AND trim(organization)<>''
		AND (id=2 OR id IN (SELECT user_id FROM demo_community_accounts))`
	if _, err := tx.ExecContext(ctx, `INSERT INTO organizations(name)
		SELECT DISTINCT trim(organization) FROM users WHERE `+organizers+` ON CONFLICT(name) DO NOTHING`); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `UPDATE users
		SET organization_id=(SELECT id FROM organizations WHERE name=trim(users.organization))
		WHERE `+organizers)
	return err
}
