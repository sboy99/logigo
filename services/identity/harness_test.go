package identity_test

import (
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/dbtest"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/identity"
)

// databaseURLVar is the variable the program reads too. The tests use only its
// server and credentials: each makes a database of its own.
const databaseURLVar = "IDENTITY_DATABASE_URL"

const databaseTimeout = 30 * time.Second

// newDatabase returns a pool on an empty database of the test's own.
func newDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return dbtest.New(t, databaseURLVar, "identity_test_")
}

type service struct {
	url     string
	handler http.Handler
	db      *pgxpool.Pool
	logs    *servicetest.LogBuffer
	bus     *membus.Bus
	// key is what the service signs tokens with.
	key ed25519.PrivateKey
}

// newService builds Identity on a new database and serves its routes.
func newService(t *testing.T) service {
	t.Helper()

	return serve(t, newDatabase(t))
}

// serve builds Identity on db and serves its routes until the test ends.
func serve(t *testing.T, db *pgxpool.Pool) service {
	t.Helper()

	logger, logs := servicetest.NewLogger()
	bus := membus.New(logger)
	key := newSigningKey(t)
	app, err := identity.New(t.Context(), identity.Deps{
		DB:         db,
		Publisher:  bus,
		Logger:     logger,
		SigningKey: key,
	})
	if err != nil {
		t.Fatalf("new identity: %v", err)
	}

	url, handler := servicetest.Serve(t, logger, app.Routes)

	return service{url: url, handler: handler, db: db, logs: logs, bus: bus, key: key}
}

func newSigningKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	return servicetest.NewKey(t)
}

// envelope is the shape of every Identity response.
type envelope = servicetest.Envelope

type response struct {
	status int
	body   string
	envelope
}

// errorMessage returns the envelope's error, or "" if it is null.
func (r response) errorMessage() string {
	return r.ErrorMessage()
}

// post sends body and decodes the reply. It is safe to call from any goroutine.
func (s service) post(t *testing.T, path, body string) response {
	t.Helper()

	status, raw, got := servicetest.Call(t, http.MethodPost, s.url+path, "", body)
	return response{status: status, body: raw, envelope: got}
}

func (s service) register(t *testing.T, email, password string) response {
	t.Helper()

	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		t.Errorf("marshal: %v", err)
		return response{}
	}
	return s.post(t, "/register", string(body))
}
