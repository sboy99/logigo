package user_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/platform/servicetest"
)

// newDuplicatingService builds User on a bus that delivers every nth event
// twice, or none for 0.
func newDuplicatingService(t *testing.T, n int) service {
	t.Helper()

	return serve(t, newDatabase(t), servicetest.NewKey(t), membus.DuplicateEvery(n))
}

// watch subscribes to user.registered beside User, so that it gets as many
// copies as User does, and calls handle for each.
func (s service) watch(t *testing.T, handle func()) {
	t.Helper()

	err := s.bus.Subscribe(events.UserRegisteredTopic, func(context.Context, []byte) error {
		handle()
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
}

func TestARegistrationTheBusDuplicatesLeavesOneProfile(t *testing.T) {
	s := newDuplicatingService(t, 1)
	var delivered atomic.Int32
	s.watch(t, func() { delivered.Add(1) })
	event := registration("ada@example.com")

	s.publishEvent(t, event)
	s.close(t)

	if got := delivered.Load(); got != 2 {
		t.Errorf("delivered %d times, want 2", got)
	}
	if got := readProfile(t, s.profileOf(t, event.UserID)); got.Email != "ada@example.com" {
		t.Errorf("profile = %+v, want ada@example.com", got)
	}
	if lines := s.logs.ErrorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

func TestWithDuplicationOffEachEventIsDeliveredOnce(t *testing.T) {
	s := newDuplicatingService(t, 0)
	var delivered atomic.Int32
	s.watch(t, func() { delivered.Add(1) })

	for range 5 {
		s.publishEvent(t, registration("ada@example.com"))
	}
	s.close(t)

	if got := delivered.Load(); got != 5 {
		t.Errorf("delivered %d times, want 5", got)
	}
}

func TestOnlyEveryNthEventIsDeliveredTwice(t *testing.T) {
	s := newDuplicatingService(t, 3)

	// User logs each delivery of a payload it cannot read.
	ids := []string{"event-1", "event-2", "event-3", "event-4", "event-5", "event-6"}
	for _, id := range ids {
		s.publish(t, id, []byte(`{`))
	}
	s.close(t)

	logs := strings.Join(s.logs.ErrorLines(), "")
	for i, want := range []int{1, 1, 2, 1, 1, 2} {
		if got := strings.Count(logs, `"event_id":"`+ids[i]+`"`); got != want {
			t.Errorf("%s handled %d times, want %d", ids[i], got, want)
		}
	}
}

func TestClosingTheBusWaitsForBothCopiesRunningAtOnce(t *testing.T) {
	s := newDuplicatingService(t, 1)
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	// Both copies are released however the test ends.
	t.Cleanup(func() { close(release) })
	var finished atomic.Int32
	s.watch(t, func() {
		entered <- struct{}{}
		<-release
		finished.Add(1)
	})

	s.publishEvent(t, registration("ada@example.com"))
	// Neither copy has been released, so both are running.
	for range 2 {
		select {
		case <-entered:
		case <-time.After(servicetest.DeliveryTimeout):
			t.Fatal("the two copies did not run at once")
		}
	}

	release <- struct{}{} // one copy
	expired, cancel := context.WithCancel(t.Context())
	cancel()
	if err := s.bus.Close(expired); !errors.Is(err, context.Canceled) {
		t.Errorf("Close with a copy running returned %v, want %v", err, context.Canceled)
	}
	release <- struct{}{} // the other
	s.close(t)

	if got := finished.Load(); got != 2 {
		t.Errorf("%d copies finished before Close returned, want 2", got)
	}
}
