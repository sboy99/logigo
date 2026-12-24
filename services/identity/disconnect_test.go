package identity_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/servicetest"
)

// awaitBlockedInsert returns once a statement is waiting for a lock in the test's
// database. Postgres cannot announce that, so it is asked until it says so.
func (s service) awaitBlockedInsert(t *testing.T) {
	t.Helper()

	const query = `SELECT EXISTS (SELECT 1 FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%INSERT INTO accounts%')`
	ctx, cancel := context.WithTimeout(t.Context(), servicetest.DeliveryTimeout)
	defer cancel()
	ticker := time.NewTicker(10 * time.Millisecond)
	defer ticker.Stop()
	for blocked := false; !blocked; {
		if err := s.db.QueryRow(ctx, query).Scan(&blocked); err != nil {
			t.Fatalf("look for the blocked insert: %v", err)
		}
		if !blocked {
			receive(t, ticker.C)
		}
	}
}

func TestAClientLeavingDuringTheSaveStillGetsItsAccountAnnounced(t *testing.T) {
	s := newService(t)
	payloads := s.subscribe(t)
	// The same routes, telling the test when the server sees the client leave.
	gone := make(chan struct{})
	handler := s.handler
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		context.AfterFunc(r.Context(), func() { close(gone) })
		handler.ServeHTTP(w, r)
	}))
	t.Cleanup(server.Close)

	// Hold the save back, so that the client leaves in the middle of it.
	lock, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	t.Cleanup(func() { _ = lock.Rollback(context.Background()) })
	if _, err := lock.Exec(t.Context(), "LOCK TABLE accounts IN EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	ctx, leave := context.WithCancel(t.Context())
	defer leave()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, server.URL+"/register",
		strings.NewReader(`{"email":"ada@example.com","password":"`+testPassword+`"}`))
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	left := make(chan error, 1)
	go func() {
		res, err := http.DefaultClient.Do(req)
		if err == nil {
			res.Body.Close()
		}
		left <- err
	}()
	s.awaitBlockedInsert(t)
	leave()
	receive(t, left)
	receive(t, gone)
	if err := lock.Rollback(t.Context()); err != nil {
		t.Fatalf("release the lock: %v", err)
	}

	var event events.UserRegistered
	if err := json.Unmarshal(receive(t, payloads), &event); err != nil {
		t.Fatalf("payload: %v", err)
	}
	if event.Email != "ada@example.com" {
		t.Errorf("event email = %q, want ada@example.com", event.Email)
	}
	if got := s.login(t, "ada@example.com", testPassword); got.Status != http.StatusOK {
		t.Errorf("login = %d %s, want 200", got.Status, got.Body)
	}
}
