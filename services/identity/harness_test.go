package identity_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/services/identity"
)

// databaseURLVar is the variable the program reads too. The tests use only its
// server and credentials: each makes a database of its own.
const databaseURLVar = "IDENTITY_DATABASE_URL"

const databaseTimeout = 30 * time.Second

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

	// The identity database may not exist yet, so connect to one that does.
	serverConfig := config.ConnConfig.Copy()
	serverConfig.Database = "postgres"
	server, err := pgx.ConnectConfig(ctx, serverConfig)
	if err != nil {
		t.Fatalf("connect to Postgres: %v", err)
	}
	name := "identity_test_" + strings.ToLower(rand.Text())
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

// logBuffer collects the service's log, which its goroutines write.
type logBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

type service struct {
	url     string
	handler http.Handler
	db      *pgxpool.Pool
	logs    *logBuffer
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

	logs := &logBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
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

	router := httpserver.NewRouter(logger)
	app.Routes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	return service{url: server.URL, handler: router, db: db, logs: logs, bus: bus, key: key}
}

func newSigningKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return key
}

// envelope is the shape of every Identity response.
type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *string         `json:"error"`
}

type response struct {
	status int
	body   string
	envelope
}

// errorMessage returns the envelope's error, or "" if it is null.
func (r response) errorMessage() string {
	if r.Error == nil {
		return ""
	}
	return *r.Error
}

// post sends body and decodes the reply. It reports failures without stopping
// the test, so it is safe to call from any goroutine.
func (s service) post(t *testing.T, path, body string) response {
	t.Helper()

	res, err := http.Post(s.url+path, "application/json", strings.NewReader(body))
	if err != nil {
		t.Errorf("POST %s: %v", path, err)
		return response{}
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
		return response{}
	}
	got := response{status: res.StatusCode, body: string(raw)}
	if err := json.Unmarshal(raw, &got.envelope); err != nil {
		t.Errorf("body %q is not an envelope: %v", raw, err)
	}
	return got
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
