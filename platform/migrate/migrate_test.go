package migrate_test

import (
	"context"
	"crypto/rand"
	"log/slog"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/migrate"
)

// databaseURLVar is borrowed for its server and credentials only: each test
// makes a database of its own.
const databaseURLVar = "IDENTITY_DATABASE_URL"

const databaseTimeout = 30 * time.Second

var discard = slog.New(slog.DiscardHandler)

// newDatabase creates an empty database, dropped when the test ends, and
// returns a pool connected to it. It fails the test if Postgres is unavailable.
func newDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv(databaseURLVar)
	if url == "" {
		t.Fatalf("%s is not set: these tests need the Compose Postgres, see .env.example", databaseURLVar)
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", databaseURLVar, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), databaseTimeout)
	defer cancel()

	serverConfig := config.ConnConfig.Copy()
	serverConfig.Database = "postgres"
	server, err := pgx.ConnectConfig(ctx, serverConfig)
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	name := "migrate_test_" + strings.ToLower(rand.Text())
	if _, err := server.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		ctx, cancel := context.WithTimeout(context.Background(), databaseTimeout)
		defer cancel()
		if _, err := server.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
		if err := server.Close(ctx); err != nil {
			t.Errorf("close: %v", err)
		}
	})

	config.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	// Cleanups run last in, first out, so this closes before the drop.
	t.Cleanup(pool.Close)
	return pool
}

// createNotes is what a service embeds, and addNote is the same service one
// release later. The sleep keeps one copy inside the new migration while the
// other looks for work.
var (
	createNotes = fstest.MapFS{
		"migrations/00001_create_notes.sql": {Data: []byte("-- +goose Up\nCREATE TABLE notes (text text NOT NULL);\n")},
	}
	addNote = fstest.MapFS{
		"migrations/00001_create_notes.sql": createNotes["migrations/00001_create_notes.sql"],
		"migrations/00002_add_note.sql": {Data: []byte(`-- +goose Up
SELECT pg_sleep(0.2);
INSERT INTO notes VALUES ('first');
`)},
	}
)

func countNotes(t *testing.T, db *pgxpool.Pool) int {
	t.Helper()

	var count int
	if err := db.QueryRow(t.Context(), "SELECT count(*) FROM notes").Scan(&count); err != nil {
		t.Fatalf("count notes: %v", err)
	}
	return count
}

func TestUpAppliesEachMigrationOnceWhenCopiesStartTogether(t *testing.T) {
	db := newDatabase(t)
	// A new database would hide a missing lock: goose makes a copy that loses
	// the race to create its version table wait while the winner migrates.
	if err := migrate.Up(t.Context(), db, createNotes, discard); err != nil {
		t.Fatalf("first Up returned %v, want nil", err)
	}
	// Each copy that has to wait adds goose's five seconds between tries.
	const copies = 2

	start := make(chan struct{})
	results := make(chan error, copies)
	for range copies {
		go func() {
			<-start
			results <- migrate.Up(t.Context(), db, addNote, discard)
		}()
	}
	close(start)

	for range copies {
		if err := <-results; err != nil {
			t.Errorf("Up returned %v, want nil", err)
		}
	}
	if got := countNotes(t, db); got != 1 {
		t.Errorf("notes = %d, want 1", got)
	}
	// The caller owns the pool, so it must still be open.
	if err := db.Ping(t.Context()); err != nil {
		t.Errorf("Ping after Up returned %v, want nil", err)
	}
}

func TestUpReportsAFailedMigration(t *testing.T) {
	broken := fstest.MapFS{
		"migrations/00001_broken.sql": {Data: []byte("-- +goose Up\nCREATE TABLE;\n")},
	}

	err := migrate.Up(t.Context(), newDatabase(t), broken, discard)

	if err == nil || !strings.Contains(err.Error(), "syntax error") {
		t.Errorf("Up returned %v, want the migration's syntax error", err)
	}
}

func TestUpFailsWithoutAMigrationsFolder(t *testing.T) {
	err := migrate.Up(t.Context(), newDatabase(t), fstest.MapFS{}, discard)

	if err == nil {
		t.Error("Up returned nil, want an error")
	}
}
