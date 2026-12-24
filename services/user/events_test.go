package user_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
)

// errorLines returns the service's log entries at error level.
func (s service) errorLines() []string {
	var lines []string
	for line := range strings.Lines(s.logs.String()) {
		if strings.Contains(line, `"level":"ERROR"`) {
			lines = append(lines, line)
		}
	}
	return lines
}

func TestARegistrationDeliveredAgainChangesNothing(t *testing.T) {
	first := newService(t)
	event := registration("ada@example.com")
	first.publishEvent(t, event)
	first.close(t)
	created := readProfile(t, first.profileOf(t, event.UserID))

	// A second start on the same database, with a bus that is still open.
	restarted := serve(t, first.db, first.key)
	again := event
	again.Email = "changed@example.com" // so that an overwrite would show
	restarted.publishEvent(t, again)
	restarted.close(t)

	if got := readProfile(t, restarted.profileOf(t, event.UserID)); got != created {
		t.Errorf("profile = %+v, want it unchanged: %+v", got, created)
	}
	if lines := restarted.errorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

func TestCopiesOfARegistrationHandledAtOnceReportNoError(t *testing.T) {
	s := newService(t)
	event := registration("ada@example.com")

	// The bus runs each delivery on a goroutine of its own.
	for range 10 {
		s.publishEvent(t, event)
	}
	s.close(t)

	if got := readProfile(t, s.profileOf(t, event.UserID)); got.Email != "ada@example.com" {
		t.Errorf("profile = %+v, want ada@example.com", got)
	}
	if lines := s.errorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

func TestAnUnusableRegistrationCreatesNoProfileAndIsLogged(t *testing.T) {
	event := registration("ada@example.com")
	encode := func(change func(*events.UserRegistered)) string {
		changed := event
		change(&changed)
		payload, err := json.Marshal(changed)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(payload)
	}
	userID := `"user_id":"` + event.UserID.String() + `"`

	tests := map[string]struct{ payload, logged string }{
		"not JSON": {`{`, "unreadable payload"},
		"a user id that is not a UUID": {
			`{"version":1,"user_id":"ada","email":"ada@example.com"}`, "unreadable payload"},
		"no user id": {
			encode(func(e *events.UserRegistered) { e.UserID = uuid.UUID{} }), "unreadable payload"},
		"no email": {
			encode(func(e *events.UserRegistered) { e.Email = "" }), "unreadable payload"},
		"no version": {
			`{` + userID + `,"email":"ada@example.com"}`, "unsupported version 0"},
		"a later version": {
			encode(func(e *events.UserRegistered) { e.Version = 2 }), "unsupported version 2"},
		// A later version may give a field another shape.
		"a later version with another shape": {
			`{"version":2,` + userID + `,"email":["ada@example.com"]}`, "unsupported version 2"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			s := newService(t)

			s.publish(t, "event-1", []byte(test.payload))
			s.close(t)

			if got := s.profileOf(t, event.UserID); got.status != http.StatusNotFound {
				t.Errorf("response = %d %s, want 404", got.status, got.body)
			}
			logs := strings.Join(s.errorLines(), "")
			for _, want := range []string{`"event_id":"event-1"`, test.logged} {
				if !strings.Contains(logs, want) {
					t.Errorf("errors = %s, want %s", logs, want)
				}
			}
		})
	}
}

func TestAFailedCreationIsLoggedWithTheEventID(t *testing.T) {
	s := newService(t)
	event := registration("ada@example.com")
	s.db.Close() // every query fails from here

	s.publishEvent(t, event)
	s.close(t)

	logs := strings.Join(s.errorLines(), "")
	for _, want := range []string{`"event_id":"` + event.EventID.String() + `"`, "create profile"} {
		if !strings.Contains(logs, want) {
			t.Errorf("errors = %s, want %s", logs, want)
		}
	}
}

func TestAStuckDatabaseDoesNotHoldADeliveryForEver(t *testing.T) {
	s := newService(t)
	event := registration("ada@example.com")
	// Holding this lock makes every insert wait.
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	// t.Context is already cancelled during cleanup.
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(t.Context(), "LOCK TABLE profiles IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	started := time.Now()

	s.publishEvent(t, event)
	s.close(t)

	if waited := time.Since(started); waited > deliveryTimeout/2 {
		t.Errorf("the delivery took %v, want it bounded", waited)
	}
	logs := strings.Join(s.errorLines(), "")
	for _, want := range []string{`"event_id":"` + event.EventID.String() + `"`, "context deadline exceeded"} {
		if !strings.Contains(logs, want) {
			t.Errorf("errors = %s, want %s", logs, want)
		}
	}
}
