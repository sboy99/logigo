package identity_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
)

const deliveryTimeout = 10 * time.Second

// subscribe returns the channel that receives every user.registered payload.
func (s service) subscribe(t *testing.T) <-chan []byte {
	t.Helper()

	payloads := make(chan []byte, 10)
	err := s.bus.Subscribe(events.UserRegisteredTopic, func(_ context.Context, payload []byte) error {
		payloads <- payload
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	return payloads
}

// receive returns the next value on values, failing the test if none arrives.
func receive[T any](t *testing.T, values <-chan T) T {
	t.Helper()

	select {
	case value := <-values:
		return value
	case <-time.After(deliveryTimeout):
		t.Fatal("nothing arrived")
		panic("unreachable")
	}
}

func TestRegisterPublishesUserRegistered(t *testing.T) {
	s := newService(t)
	payloads := s.subscribe(t)
	before := time.Now()

	got := s.register(t, " Ada@Example.com ", testPassword)

	if got.status != http.StatusCreated {
		t.Fatalf("response = %d %s, want 201", got.status, got.body)
	}
	var created account
	if err := json.Unmarshal(got.Data, &created); err != nil {
		t.Fatalf("data: %v", err)
	}
	// The field names are the contract, so decode without the contract type.
	var event map[string]any
	payload := receive(t, payloads)
	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatalf("payload %q: %v", payload, err)
	}
	if len(event) != 5 {
		t.Errorf("event = %v, want only version, event_id, user_id, email and occurred_at", event)
	}
	if event["version"] != float64(1) {
		t.Errorf("version = %v, want 1", event["version"])
	}
	if event["user_id"] != created.ID {
		t.Errorf("user_id = %v, want %s", event["user_id"], created.ID)
	}
	if event["email"] != "ada@example.com" {
		t.Errorf("email = %v, want ada@example.com", event["email"])
	}
	eventID, _ := event["event_id"].(string)
	if _, err := uuid.Parse(eventID); err != nil || eventID == created.ID {
		t.Errorf("event_id = %q, want its own UUID", eventID)
	}
	occurredAt, _ := event["occurred_at"].(string)
	at, err := time.Parse(time.RFC3339Nano, occurredAt)
	if err != nil || at.Before(before) || at.After(time.Now()) {
		t.Errorf("occurred_at = %q, want the time of registration", occurredAt)
	}
}

// onRegistered subscribes handle to user.registered.
func (s service) onRegistered(t *testing.T, handle func()) {
	t.Helper()

	err := s.bus.Subscribe(events.UserRegisteredTopic, func(context.Context, []byte) error {
		handle()
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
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

func TestRegisterDoesNotWaitForSubscribers(t *testing.T) {
	s := newService(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	s.onRegistered(t, func() { <-release })

	statuses := make(chan int, 1)
	go func() { statuses <- s.register(t, "ada@example.com", testPassword).status }()

	if status := receive(t, statuses); status != http.StatusCreated {
		t.Errorf("status = %d, want 201", status)
	}
}

func TestClosingTheBusWaitsForPendingDeliveries(t *testing.T) {
	s := newService(t)
	entered := make(chan struct{})
	release := make(chan struct{})
	finished := make(chan struct{})
	s.onRegistered(t, func() {
		close(entered)
		<-release
		close(finished)
	})
	s.register(t, "ada@example.com", testPassword)
	receive(t, entered)

	expired, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.bus.Close(expired); !errors.Is(err, context.Canceled) {
		t.Errorf("Close with a delivery pending returned %v, want %v", err, context.Canceled)
	}

	close(release)
	s.close(t)
	select {
	case <-finished:
	default:
		t.Error("Close returned before the handler finished")
	}
}

func TestABadHandlerIsLoggedAndContained(t *testing.T) {
	s := newService(t)
	err := s.bus.Subscribe(events.UserRegisteredTopic, func(context.Context, []byte) error {
		return errors.New("handler failed on purpose")
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	s.onRegistered(t, func() { panic("handler panicked on purpose") })
	payloads := s.subscribe(t)

	for _, email := range []string{"ada@example.com", "bob@example.com"} {
		if got := s.register(t, email, testPassword); got.status != http.StatusCreated {
			t.Fatalf("%s: response = %d %s, want 201", email, got.status, got.body)
		}
		receive(t, payloads)
	}
	s.close(t)

	logs := s.logs.String()
	for _, want := range []string{"handler failed on purpose", "handler panicked on purpose", events.UserRegisteredTopic} {
		if !strings.Contains(logs, want) {
			t.Errorf("log = %s, want %q", logs, want)
		}
	}
}

func TestARefusedRegistrationPublishesNothing(t *testing.T) {
	s := newService(t)
	payloads := s.subscribe(t)

	s.register(t, "ada@example.com", testPassword)

	for _, got := range []response{
		s.register(t, "ADA@example.com", testPassword),
		s.register(t, "not an email", testPassword),
		s.register(t, "bob@example.com", "short"),
	} {
		if got.status == http.StatusCreated {
			t.Errorf("response = %d %s, want a refusal", got.status, got.body)
		}
	}
	s.close(t) // every delivery has now happened

	if len(payloads) != 1 {
		t.Errorf("%d events, want one, for the only account created", len(payloads))
	}
}

func TestUserRegisteredIsPublishedAfterTheAccountIsSaved(t *testing.T) {
	s := newService(t)
	statuses := make(chan int, 1)
	s.onRegistered(t, func() {
		// Only a saved account can make this a conflict.
		statuses <- s.register(t, "ada@example.com", testPassword).status
	})

	s.register(t, "ada@example.com", testPassword)

	if status := receive(t, statuses); status != http.StatusConflict {
		t.Errorf("registering again from the handler = %d, want 409", status)
	}
}

func TestRegisterSucceedsAndLogsWhenPublishingFails(t *testing.T) {
	s := newService(t)
	s.close(t) // a closed bus refuses events

	got := s.register(t, "ada@example.com", testPassword)

	if got.status != http.StatusCreated {
		t.Fatalf("response = %d %s, want 201", got.status, got.body)
	}
	var created account
	if err := json.Unmarshal(got.Data, &created); err != nil {
		t.Fatalf("data: %v", err)
	}
	logs := s.logs.String()
	for _, want := range []string{`"user_id":"` + created.ID + `"`, "event bus is closed"} {
		if !strings.Contains(logs, want) {
			t.Errorf("log = %s, want %s", logs, want)
		}
	}
}

func TestClosingTheBusAlsoDeliversWhatHandlersPublish(t *testing.T) {
	s := newService(t)
	const followUp = "test.follow_up"
	release := make(chan struct{})
	followed := make(chan struct{}, 1)
	if err := s.bus.Subscribe(followUp, func(context.Context, []byte) error {
		followed <- struct{}{}
		return nil
	}); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	s.onRegistered(t, func() {
		<-release
		if err := s.bus.Publish(context.Background(), followUp, "follow-up-1", nil); err != nil {
			t.Errorf("publish: %v", err)
		}
	})
	s.register(t, "ada@example.com", testPassword)

	// Start closing while the first delivery is still held.
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	_ = s.bus.Close(expired)
	close(release)
	s.close(t)

	if len(followed) != 1 {
		t.Error("the follow-up event was not delivered before Close returned")
	}
}

func TestGivingUpOnTheDrainLogsTheAbandonedEvents(t *testing.T) {
	s := newService(t)
	payloads := s.subscribe(t)
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	s.onRegistered(t, func() { <-release })
	s.register(t, "ada@example.com", testPassword)
	var event events.UserRegistered
	if err := json.Unmarshal(receive(t, payloads), &event); err != nil {
		t.Fatalf("payload: %v", err)
	}

	expired, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.bus.Close(expired); !errors.Is(err, context.Canceled) {
		t.Fatalf("Close returned %v, want %v", err, context.Canceled)
	}

	want := `"topic":"user.registered","event_id":"` + event.EventID.String() + `"`
	if logs := s.logs.String(); !strings.Contains(logs, want) {
		t.Errorf("log = %s, want %s", logs, want)
	}
}
