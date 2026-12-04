package core

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestSeedDemoReviewsUsesModerationPipeline(t *testing.T) {
	ctx := t.Context()
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "demo.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	policy, err := moderation.DemoPolicy()
	if err != nil {
		t.Fatal(err)
	}
	store := Store{DB: db, Now: time.Now, Policy: policy, ReviewEnabled: true}
	if err := store.SeedDemoReferences(ctx); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := store.SeedDemoReviews(ctx, true, true); err != nil {
			t.Fatal(err)
		}
	}
	var cases, queued, rejected int
	err = db.QueryRowContext(ctx, `SELECT count(*), count(j.id), count(d.id)
		FROM moderation_audit a JOIN tasks t ON t.id=a.entity_id
		JOIN moderation_submission_trace x ON x.version_id=t.current_version_id
		LEFT JOIN verification_jobs j ON j.version_id=x.version_id AND j.status='QUEUED'
		LEFT JOIN moderation_decisions d ON d.version_id=x.version_id AND d.source='RULE' AND d.outcome='REJECTED'
		WHERE a.action IN ('SEED_DEMO_REVIEW_L0','SEED_DEMO_REVIEW_L1','SEED_DEMO_REVIEW_L2')`).Scan(&cases, &queued, &rejected)
	if err != nil || cases != 3 || queued != 2 || rejected != 1 {
		t.Fatalf("unexpected demo cases=%d jobs=%d rule decisions=%d: %v", cases, queued, rejected, err)
	}
}
