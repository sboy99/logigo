// Package dbtest gives each test a database of its own on a real Postgres
// server. Only tests import it.
package dbtest

import (
	"context"
	"crypto/rand"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// timeout bounds creating a database and, later, dropping it.
const timeout = 30 * time.Second

// New creates an empty database, dropped when the test ends, and returns a pool
// connected to it. Its name starts with prefix. urlVar names the environment
// variable holding a connection string, of which only the server and credentials
// are used. It fails the test if Postgres is unavailable.
func New(t testing.TB, urlVar, prefix string) *pgxpool.Pool {
	t.Helper()

	url := os.Getenv(urlVar)
	if url == "" {
		t.Fatalf("%s is not set: these tests need the Compose Postgres, see .env.example", urlVar)
	}
	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("parse %s: %v", urlVar, err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), timeout)
	defer cancel()

	// The database the string names may not exist yet, so connect to one that
	// does.
	serverConfig := config.ConnConfig.Copy()
	serverConfig.Database = "postgres"
	server, err := pgx.ConnectConfig(ctx, serverConfig)
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	name := prefix + strings.ToLower(rand.Text())
	if _, err := server.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		// t.Context is already cancelled during cleanup.
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		if _, err := server.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)"); err != nil {
			t.Errorf("drop database: %v", err)
		}
		if err := server.Close(ctx); err != nil {
			t.Errorf("close: %v", err)
		}
	})

	databaseConfig := config.Copy()
	databaseConfig.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, databaseConfig)
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	// Cleanups run last in, first out, so this closes before the drop.
	t.Cleanup(pool.Close)
	return pool
}
