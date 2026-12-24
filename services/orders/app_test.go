package orders_test

import (
	"context"
	"crypto/ed25519"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/orders"
)

// deps is a complete set for db, for a test to break one part of.
func deps(t *testing.T, db *pgxpool.Pool) orders.Deps {
	t.Helper()

	logger := slog.New(slog.DiscardHandler)
	return orders.Deps{
		DB:              db,
		Publisher:       membus.New(logger),
		Subscriber:      membus.New(logger),
		Addresses:       &addressBook{},
		VerificationKey: servicetest.NewKey(t).Public().(ed25519.PublicKey),
		Logger:          logger,
	}
}

func TestNewFailsWhenTheDatabaseIsUnreachable(t *testing.T) {
	// Nothing listens on port 1.
	db, err := pgxpool.New(t.Context(), "postgres://logigo:secret@127.0.0.1:1/orders")
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(db.Close)
	ctx, cancel := context.WithTimeout(t.Context(), servicetest.DatabaseTimeout)
	defer cancel()

	_, err = orders.New(ctx, deps(t, db))

	if err == nil || !strings.Contains(err.Error(), "connect to the orders database") {
		t.Errorf("New returned %v, want a connection error", err)
	}
	if err != nil && strings.Contains(err.Error(), "secret") {
		t.Errorf("error %q holds the database password", err)
	}
}

func TestNewFailsWithoutAVerificationKey(t *testing.T) {
	given := deps(t, newDatabase(t))
	given.VerificationKey = nil

	_, err := orders.New(t.Context(), given)

	if err == nil || !strings.Contains(err.Error(), "verification key") {
		t.Errorf("New returned %v, want a verification key error", err)
	}
}

func TestNewFailsWhenItCannotMigrate(t *testing.T) {
	db := newDatabase(t)
	// A table in the way of the first migration.
	if _, err := db.Exec(t.Context(), "CREATE TABLE orders (id int)"); err != nil {
		t.Fatalf("create table: %v", err)
	}

	_, err := orders.New(t.Context(), deps(t, db))

	if err == nil || !strings.Contains(err.Error(), "migrate the orders database") {
		t.Errorf("New returned %v, want a migration error", err)
	}
}
