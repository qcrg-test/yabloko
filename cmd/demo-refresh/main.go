package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/qcrg-test/yabloko/internal/core"
	"github.com/qcrg-test/yabloko/internal/moderation"
	"github.com/qcrg-test/yabloko/internal/reportverify"
	"github.com/qcrg-test/yabloko/internal/semantic"
	"github.com/qcrg-test/yabloko/internal/storage"
	"github.com/qcrg-test/yabloko/web"
)

//go:embed assets/*.jpg
var sourceFiles embed.FS

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	database := flag.String("database", "", "existing demo SQLite database")
	uploads := flag.String("uploads", "", "existing local photo storage")
	ollama := flag.String("ollama", "http://127.0.0.1:11435", "Ollama URL for actual embeddings")
	model := flag.String("embedding-model", "embeddinggemma:300m", "embedding model")
	apply := flag.Bool("apply", false, "refresh an offline demo database after creating a backup")
	flag.Parse()
	if !*apply || *database == "" || *uploads == "" {
		return errors.New("specify -apply, -database and -uploads after stopping the demo server and backing up its data")
	}
	if _, err := os.Stat(*database); err != nil {
		return err
	}
	ctx := context.Background()
	db, err := storage.Open(ctx, *database)
	if err != nil {
		return err
	}
	defer db.Close()
	policy, err := moderation.DemoPolicy()
	if err != nil {
		return err
	}
	assets, err := fs.Sub(sourceFiles, "assets")
	if err != nil {
		return err
	}
	// The isolated demonstration exercises both explicitly enabled decisions.
	// The server still gets its own report policy and providers from Compose.
	store := core.Store{DB: db, Now: time.Now, Policy: policy, UploadDir: *uploads,
		ReportPolicy: reportverify.Policy{AllowApprove: true, AllowReject: true}}
	return store.RefreshDemo(ctx, assets, &semantic.Ollama{BaseURL: *ollama, Model: *model}, web.DemoImpactPhoto)
}
