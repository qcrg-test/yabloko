package core

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestSeedDemoReportTasks(t *testing.T) {
	ctx := t.Context()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Now: time.Now}
	if err := storage.SeedDemoCommunity(ctx, db, store.Now()); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.SeedDemoReportTasks(ctx); err != nil {
			t.Fatal(err)
		}
	}
	var tasks, owners, photos int
	err = db.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT u.organization_id),
		sum(json_extract(v.verification_json,'$[0].photo_required') IS 1)
		FROM task_versions v JOIN tasks t ON v.id=t.current_version_id JOIN users u ON u.id=t.organizer_id
		JOIN organizations o ON o.id=u.organization_id AND o.name=v.customer
		WHERE t.status='PUBLISHED' AND json_extract(v.report_verification_json,'$.mode')='automatic'`).Scan(&tasks, &owners, &photos)
	if err != nil || tasks != 3 || owners != 3 || photos != 1 {
		t.Fatalf("unexpected demo report tasks=%d organizations=%d photo tasks=%d: %v", tasks, owners, photos, err)
	}
}
