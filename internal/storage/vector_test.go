package storage

import (
	"context"
	"path/filepath"
	"testing"

	_ "modernc.org/sqlite/vec"
)

func TestSQLiteVecCosine(t *testing.T) {
	db, err := Open(context.Background(), filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, query := range []string{
		"CREATE VIRTUAL TABLE probe USING vec0(embedding float[3] distance_metric=cosine)",
		"INSERT INTO probe(rowid, embedding) VALUES (1, '[1,0,0]'), (2, '[0,1,0]')",
	} {
		if _, err := db.Exec(query); err != nil {
			t.Fatal(err)
		}
	}
	var id int
	var distance float64
	err = db.QueryRow("SELECT rowid, distance FROM probe WHERE embedding MATCH '[1,0,0]' AND k=1 ORDER BY distance").Scan(&id, &distance)
	if err != nil || id != 1 || distance != 0 {
		t.Fatalf("nearest = (%d, %f), error = %v", id, distance, err)
	}
}
