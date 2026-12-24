package orders_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/orders"
)

func TestAnUnusableEventChangesNothingAndIsLogged(t *testing.T) {
	topics := []string{events.PaymentSucceededTopic, events.PaymentFailedTopic,
		events.ShipmentAssignedTopic, events.ShipmentDeliveredTopic, events.ShipmentFailedTopic}
	// ORDER stands for the booked order's id.
	tests := map[string]struct{ payload, logged string }{
		"not JSON": {`{`, "unreadable payload"},
		"an order id that is not a UUID": {
			`{"version":1,"order_id":"first"}`, "unreadable payload"},
		"no order id":     {`{"version":1}`, "unreadable payload"},
		"no version":      {`{"order_id":"ORDER"}`, "unsupported version 0"},
		"a later version": {`{"version":2,"order_id":"ORDER"}`, "unsupported version 2"},
		// A later version may give a field another shape.
		"a later version with another shape": {
			`{"version":2,"order_id":["ORDER"]}`, "unsupported version 2"},
		"an unknown order": {
			`{"version":1,"order_id":"` + uuid.NewV7().String() + `"}`, "order not found"},
	}
	for name, test := range tests {
		for _, topic := range topics {
			t.Run(topic+" with "+name, func(t *testing.T) {
				s := newService(t)
				userID, booked := s.bookedOrder(t)

				s.publish(t, topic, "event-1",
					[]byte(strings.ReplaceAll(test.payload, "ORDER", booked.ID)))
				paid := s.paidOrders(t)

				if status := s.view(t, userID, booked.ID).Status; status != "pending" {
					t.Errorf("status = %q, want pending", status)
				}
				if len(paid) != 0 {
					t.Errorf("published order.paid %+v, want none", paid)
				}
				s.wantLogged(t, `"event_id":"event-1"`, test.logged)
			})
		}
	}
}

func TestAStuckDatabaseDoesNotHoldAPaymentForEver(t *testing.T) {
	s := newService(t)
	_, booked := s.bookedOrder(t)
	// Holding this lock makes applying the event wait.
	tx, err := s.db.Begin(t.Context())
	if err != nil {
		t.Fatalf("begin: %v", err)
	}
	// t.Context is already cancelled during cleanup.
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	if _, err := tx.Exec(t.Context(), "SELECT 1 FROM orders FOR UPDATE"); err != nil {
		t.Fatalf("lock: %v", err)
	}
	event := paymentSucceeded(booked.ID)
	started := time.Now()

	s.succeed(t, event)
	s.close(t)

	if waited := time.Since(started); waited > servicetest.DeliveryTimeout/2 {
		t.Errorf("the delivery took %v, want it bounded", waited)
	}
	s.wantLogged(t, `"event_id":"`+event.EventID.String()+`"`, "context deadline exceeded")
}

// A change that cannot be recorded must not happen.
func TestAStatusIsNotSavedWithoutItsRecord(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	// Refuses every new record.
	if _, err := s.db.Exec(t.Context(),
		"ALTER TABLE status_changes ADD CONSTRAINT refused CHECK (false) NOT VALID"); err != nil {
		t.Fatalf("alter: %v", err)
	}
	event := paymentSucceeded(booked.ID)

	s.succeed(t, event)
	paid := s.paidOrders(t)

	if status := s.view(t, userID, booked.ID).Status; status != "pending" {
		t.Errorf("status = %q, want pending", status)
	}
	if len(paid) != 0 {
		t.Errorf("published order.paid %+v, want none", paid)
	}
	s.wantLogged(t, `"event_id":"`+event.EventID.String()+`"`, "record the change")
}

// refusingSubscriber is a bus that takes no subscriptions.
type refusingSubscriber struct{}

func (refusingSubscriber) Subscribe(string, messaging.Handler) error {
	return errors.New("no room")
}

func TestNewFailsWhenItCannotSubscribe(t *testing.T) {
	given := deps(t, newDatabase(t))
	given.Subscriber = refusingSubscriber{}

	_, err := orders.New(t.Context(), given)

	if err == nil || !strings.Contains(err.Error(), "subscribe to events") {
		t.Errorf("New returned %v, want a subscription error", err)
	}
}
