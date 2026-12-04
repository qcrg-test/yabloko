package core

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestPreparedDemoReportsAreScopedToSeedSubmissions(t *testing.T) {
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
	if err := store.SeedDemoReportTasks(ctx); err != nil {
		t.Fatal(err)
	}
	var task int64
	if err := db.QueryRowContext(ctx, `SELECT task_id FROM task_versions WHERE title='Сортировка макулатуры в сквере'`).Scan(&task); err != nil {
		t.Fatal(err)
	}
	enroll := func(resident int64) Participation {
		t.Helper()
		p, err := store.Enroll(ctx, resident, task)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	const body = "Макулатура отдельно. Цвет мешка синий."
	ordinary := enroll(1)
	ordinary, err = store.Report(ctx, 1, ordinary.ID, body, nil)
	if err != nil {
		t.Fatal(err)
	}
	prepared := enroll(7)
	prepared, err = store.submitEvidence(ctx, 7, prepared.ID, "report", body, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	for id, expected := range map[int64]bool{ordinary.ReportID: false, prepared.ReportID: true} {
		got, err := isPreparedDemoReport(ctx, store, id)
		if err != nil || got != expected {
			t.Fatalf("report %d: prepared=%v, error=%v", id, got, err)
		}
	}
}
