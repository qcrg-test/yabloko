package semantic_test

import (
	"context"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/semantic"
	"github.com/qcrg-test/yabloko/internal/storage"
)

func TestLiveOllamaAndSQLite(t *testing.T) {
	base, model, digest := os.Getenv("OLLAMA_BASE_URL"), os.Getenv("EMBEDDING_MODEL"), os.Getenv("EMBEDDING_MODEL_DIGEST")
	if base == "" || model == "" || digest == "" {
		t.Skip("set OLLAMA_BASE_URL, EMBEDDING_MODEL and EMBEDDING_MODEL_DIGEST for the real local integration")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	input := []string{
		"Городской субботник: волонтёры собирают мусор возле озера Кабан.",
		"Вместе очистим берег озера Кабан от мусора на субботнике.",
		"Мини-опрос о графике работы автобусов и городских маршрутах.",
	}
	vectors, err := (semantic.Ollama{BaseURL: base, Model: model}).Embed(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	db, err := storage.Open(ctx, filepath.Join(t.TempDir(), "vectors.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := storage.SeedDemo(ctx, db); err != nil {
		t.Fatal(err)
	}
	index := semantic.Index{DB: db, Space: semantic.VectorSpace{Model: model, Digest: digest, Preprocessing: "probe-v1"}}
	store := core.Store{DB: db, Now: time.Now}
	ids := make([]int64, 0, len(input))
	for n, document := range input {
		task, err := store.SaveTask(ctx, core.Account{ID: 2, Role: "organizer"}, 0, core.TaskInput{Customer: "Тестовый заказчик",
			Title: document, Description: document, Category: "Городские инициативы", WorkTypeIDs: []int64{401}, Location: "Казань", Points: 25,
			StartsAt: time.Now().Unix(), EndsAt: time.Now().Add(time.Hour).Unix(),
			Steps: []core.Step{{ID: "report", Type: "report"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, task.VersionID)
		if err := index.Put(ctx, task.VersionID, sha256.Sum256([]byte(document)), vectors[n]); err != nil {
			t.Fatal(err)
		}
	}
	matches, err := index.Nearest(ctx, ids[0], vectors[0], 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 2 || matches[0].VersionID != ids[1] || matches[0].Score <= matches[1].Score {
		t.Fatalf("unexpected cosine ranking: %+v", matches)
	}
	t.Logf("%s: dimension=%d matches=%+v", model, len(vectors[0]), matches)
}
