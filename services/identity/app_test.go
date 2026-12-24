package identity_test

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/identity"
)

func TestNewKeepsAccountsAlreadyInTheDatabase(t *testing.T) {
	first := newService(t)
	if got := first.register(t, "ada@example.com", testPassword); got.Status != http.StatusCreated {
		t.Fatalf("response = %d %s, want 201", got.Status, got.Body)
	}

	// A second start on the same database has no migrations left to apply.
	restarted := serve(t, first.db)

	if got := restarted.register(t, "ada@example.com", testPassword); got.Status != http.StatusConflict {
		t.Errorf("response = %d %s, want 409", got.Status, got.Body)
	}
}

func TestNewFailsWhenTheDatabaseIsUnreachable(t *testing.T) {
	// Nothing listens on port 1.
	db, err := pgxpool.New(t.Context(), "postgres://logigo:secret@127.0.0.1:1/identity")
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(db.Close)
	ctx, cancel := context.WithTimeout(t.Context(), servicetest.DatabaseTimeout)
	defer cancel()

	_, err = identity.New(ctx, identity.Deps{DB: db, Logger: slog.New(slog.NewJSONHandler(io.Discard, nil))})

	if err == nil || !strings.Contains(err.Error(), "connect to the identity database") {
		t.Errorf("New returned %v, want a connection error", err)
	}
	if err != nil && strings.Contains(err.Error(), "secret") {
		t.Errorf("error %q holds the database password", err)
	}
}

func TestNewFailsWithoutASigningKey(t *testing.T) {
	_, err := identity.New(t.Context(), identity.Deps{
		DB:     newDatabase(t),
		Logger: slog.New(slog.NewJSONHandler(io.Discard, nil)),
	})

	if err == nil || !strings.Contains(err.Error(), "signing key") {
		t.Errorf("New returned %v, want a signing key error", err)
	}
}
