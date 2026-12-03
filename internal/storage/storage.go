package storage

import (
	"context"
	"crypto/rand"
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/pressly/goose/v3"
	"modernc.org/sqlite"
)

func init() {
	sqlite.MustRegisterDeterministicScalarFunction("civic_lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		value, _ := args[0].(string)
		return strings.ToLower(value), nil
	})
}

//go:embed migrations/*.sql
var migrations embed.FS

func Open(ctx context.Context, path string) (*sql.DB, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: absolute}
	dsn.RawQuery = url.Values{
		"_pragma": {"busy_timeout(5000)", "foreign_keys(1)", "journal_mode(WAL)"},
		"_txlock": {"immediate"},
	}.Encode()
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	// The MVP uses short database transactions and a single writer.
	db.SetMaxOpenConns(1)
	migrationFS, err := fs.Sub(migrations, "migrations")
	if err == nil {
		var provider *goose.Provider
		provider, err = goose.NewProvider(goose.DialectSQLite3, db, migrationFS)
		if err == nil {
			_, err = provider.Up(ctx)
		}
	}
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate database: %w", err)
	}
	return db, nil
}

// Secret keeps signed attendance tokens valid across app restarts.
func Secret(ctx context.Context, db *sql.DB, name string) ([]byte, error) {
	var seed [32]byte
	rand.Read(seed[:])
	if _, err := db.ExecContext(ctx, "INSERT INTO app_secrets(name,value) VALUES (?,?) ON CONFLICT(name) DO NOTHING", name, seed[:]); err != nil {
		return nil, err
	}
	var value []byte
	err := db.QueryRowContext(ctx, "SELECT value FROM app_secrets WHERE name=?", name).Scan(&value)
	return value, err
}
