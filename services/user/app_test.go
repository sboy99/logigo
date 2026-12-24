package user_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/user"
)

// deps is a complete set for db, for a test to break one part of.
func deps(t *testing.T, db *pgxpool.Pool) user.Deps {
	t.Helper()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return user.Deps{
		DB:              db,
		Subscriber:      membus.New(logger),
		Logger:          logger,
		VerificationKey: servicetest.NewKey(t).Public().(ed25519.PublicKey),
	}
}

func TestNewFailsWhenTheDatabaseIsUnreachable(t *testing.T) {
	// Nothing listens on port 1.
	db, err := pgxpool.New(t.Context(), "postgres://logigo:secret@127.0.0.1:1/users")
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(db.Close)
	ctx, cancel := context.WithTimeout(t.Context(), servicetest.DatabaseTimeout)
	defer cancel()

	_, err = user.New(ctx, deps(t, db))

	if err == nil || !strings.Contains(err.Error(), "connect to the user database") {
		t.Errorf("New returned %v, want a connection error", err)
	}
	if err != nil && strings.Contains(err.Error(), "secret") {
		t.Errorf("error %q holds the database password", err)
	}
}

func TestNewFailsWithoutAVerificationKey(t *testing.T) {
	given := deps(t, newDatabase(t))
	given.VerificationKey = nil

	_, err := user.New(t.Context(), given)

	if err == nil || !strings.Contains(err.Error(), "verification key") {
		t.Errorf("New returned %v, want a verification key error", err)
	}
}

type refusingSubscriber struct{}

func (refusingSubscriber) Subscribe(string, messaging.Handler) error {
	return errors.New("refused on purpose")
}

func TestNewFailsWhenItCannotSubscribe(t *testing.T) {
	given := deps(t, newDatabase(t))
	given.Subscriber = refusingSubscriber{}

	_, err := user.New(t.Context(), given)

	if err == nil || !strings.Contains(err.Error(), "refused on purpose") {
		t.Errorf("New returned %v, want the subscriber's error", err)
	}
}
