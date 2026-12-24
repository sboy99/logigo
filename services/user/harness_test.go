package user_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/dbtest"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/services/user"
)

// databaseURLVar is the variable the program reads too. The tests use only its
// server and credentials: each makes a database of its own.
const databaseURLVar = "USER_DATABASE_URL"

const (
	databaseTimeout = 30 * time.Second
	deliveryTimeout = 20 * time.Second
)

// newDatabase returns a pool on an empty database of the test's own.
func newDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return dbtest.New(t, databaseURLVar, "user_test_")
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
	url  string
	db   *pgxpool.Pool
	logs *logBuffer
	bus  *membus.Bus
	// key signs the tokens the service accepts. The service has its public
	// half only.
	key ed25519.PrivateKey
}

// newService builds User on a new database and serves its routes.
func newService(t *testing.T) service {
	t.Helper()

	return serve(t, newDatabase(t), newKey(t))
}

// serve builds User on db and serves its routes until the test ends.
func serve(t *testing.T, db *pgxpool.Pool, key ed25519.PrivateKey, options ...membus.Option) service {
	t.Helper()

	logs := &logBuffer{}
	logger := slog.New(slog.NewJSONHandler(logs, nil))
	bus := membus.New(logger, options...)
	app, err := user.New(t.Context(), user.Deps{
		DB:              db,
		Subscriber:      bus,
		Logger:          logger,
		VerificationKey: key.Public().(ed25519.PublicKey),
	})
	if err != nil {
		t.Fatalf("new user: %v", err)
	}

	router := httpserver.NewRouter(logger)
	app.Routes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)

	return service{url: server.URL, db: db, logs: logs, bus: bus, key: key}
}

func newKey(t *testing.T) ed25519.PrivateKey {
	t.Helper()

	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return key
}

// registration is the event Identity publishes for a new account.
func registration(email string) events.UserRegistered {
	return events.UserRegistered{
		Version:    events.UserRegisteredVersion,
		EventID:    uuid.NewV7(),
		UserID:     uuid.NewV7(),
		Email:      email,
		OccurredAt: time.Now(),
	}
}

// publish puts payload on the user.registered topic.
func (s service) publish(t *testing.T, eventID string, payload []byte) {
	t.Helper()

	if err := s.bus.Publish(t.Context(), events.UserRegisteredTopic, eventID, payload); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

func (s service) publishEvent(t *testing.T, event events.UserRegistered) {
	t.Helper()

	payload, err := json.Marshal(event)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	s.publish(t, event.EventID.String(), payload)
}

// close waits for the bus to finish its deliveries.
func (s service) close(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), deliveryTimeout)
	defer cancel()
	if err := s.bus.Close(ctx); err != nil {
		t.Fatalf("close the bus: %v", err)
	}
}

// token signs a token for the user that expires after lifetime.
func token(t *testing.T, key ed25519.PrivateKey, userID uuid.UUID, lifetime time.Duration) string {
	t.Helper()

	signed, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.RegisteredClaims{
		Subject:   userID.String(),
		ExpiresAt: jwt.NewNumericDate(time.Now().Add(lifetime)),
	}).SignedString(key)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	return signed
}

type response struct {
	status  int
	body    string
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *string         `json:"error"`
}

// errorMessage returns the envelope's error, or "" if it is null.
func (r response) errorMessage() string {
	if r.Error == nil {
		return ""
	}
	return *r.Error
}

// get calls path with the Authorization header, or without one if it is "".
func (s service) get(t *testing.T, path, authorization string) response {
	t.Helper()

	return s.call(t, http.MethodGet, path, authorization, "")
}

// call sends body to path with the Authorization header, or without one if it is
// "".
func (s service) call(t *testing.T, method, path, authorization, body string) response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, s.url+path, strings.NewReader(body))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	got := response{status: res.StatusCode, body: string(raw)}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("body %q is not an envelope: %v", raw, err)
	}
	return got
}

// profileOf calls GET /profile as the user.
func (s service) profileOf(t *testing.T, userID uuid.UUID) response {
	t.Helper()

	return s.get(t, "/profile", "Bearer "+token(t, s.key, userID, time.Hour))
}
