// Package servicetest holds what a test needs to run a service and call it over
// HTTP. Only tests import it.
package servicetest

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/golang-jwt/jwt/v5"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/messaging/membus"
)

// The longest a test waits for a database, and for a bus to deliver.
const (
	DatabaseTimeout = 30 * time.Second
	DeliveryTimeout = 20 * time.Second
)

// LogBuffer collects a service's log, which its goroutines write.
type LogBuffer struct {
	mu     sync.Mutex
	buffer bytes.Buffer
}

// Write adds p to the log.
func (b *LogBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.Write(p)
}

// String returns everything logged so far.
func (b *LogBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buffer.String()
}

// ErrorLines returns the log's entries at error level.
func (b *LogBuffer) ErrorLines() []string {
	var lines []string
	for line := range strings.Lines(b.String()) {
		if strings.Contains(line, `"level":"ERROR"`) {
			lines = append(lines, line)
		}
	}
	return lines
}

// Publish puts an event on the bus, as another service would.
func Publish(t testing.TB, publisher messaging.Publisher, topic, eventID string, payload []byte) {
	t.Helper()

	if err := publisher.Publish(t.Context(), topic, eventID, payload); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// CloseBus waits for the bus to finish its deliveries and closes it.
func CloseBus(t testing.TB, bus *membus.Bus) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), DeliveryTimeout)
	defer cancel()
	if err := bus.Close(ctx); err != nil {
		t.Fatalf("close the bus: %v", err)
	}
}

// NewLogger returns a JSON logger and the buffer it writes to.
func NewLogger() (*slog.Logger, *LogBuffer) {
	logs := &LogBuffer{}
	return slog.New(slog.NewJSONHandler(logs, nil)), logs
}

// NewKey returns a key of the test's own for signing tokens.
func NewKey(t testing.TB) ed25519.PrivateKey {
	t.Helper()

	_, key, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	return key
}

// Serve serves the routes that addRoutes adds, as the program does, until the
// test ends.
func Serve(t testing.TB, logger *slog.Logger, addRoutes func(chi.Router)) (url string, handler http.Handler) {
	t.Helper()

	router := httpserver.NewRouter(logger)
	addRoutes(router)
	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server.URL, router
}

// Envelope is the shape of every response.
type Envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *string         `json:"error"`
}

// ErrorMessage returns the envelope's error, or "" if it is null.
func (e Envelope) ErrorMessage() string {
	if e.Error == nil {
		return ""
	}
	return *e.Error
}

// Response is what a service answered.
type Response struct {
	Status int
	// Body is the reply as it was sent.
	Body string
	Envelope
}

// Call sends body to url with the Authorization header, or without one if it is
// "", and returns the reply. It reports failures without stopping the test, so
// it is safe to call from any goroutine. Any headers are sent too.
func Call(t testing.TB, method, url, authorization, body string, headers ...http.Header) Response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Errorf("request: %v", err)
		return Response{}
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	for _, header := range headers {
		maps.Copy(req.Header, header)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Errorf("%s %s: %v", method, url, err)
		return Response{}
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Errorf("read body: %v", err)
		return Response{}
	}
	var got Envelope
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Errorf("body %q is not an envelope: %v", raw, err)
	}
	return Response{Status: res.StatusCode, Body: string(raw), Envelope: got}
}

// Token signs a login token for the user that expires after lifetime.
func Token(t testing.TB, key ed25519.PrivateKey, userID uuid.UUID, lifetime time.Duration) string {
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
