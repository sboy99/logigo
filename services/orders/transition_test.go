package orders_test

import (
	"strings"
	"testing"
	"uuid"

	"github.com/sboy99/logigo/platform/messaging/membus"
)

// restarted builds Orders again on the same database, with a bus that is still
// open, so that a test can publish after waiting for the deliveries before.
func (s service) restarted(t *testing.T) service {
	t.Helper()

	again := serveOn(t, s.db, s.key, s.addresses)
	again.addresses = s.addresses
	return again
}

// wantLogged checks that exactly one error was logged, holding every part.
func (s service) wantLogged(t *testing.T, parts ...string) {
	t.Helper()

	lines := s.errorLines()
	if len(lines) != 1 {
		t.Fatalf("errors = %v, want one", lines)
	}
	for _, part := range parts {
		if !strings.Contains(lines[0], part) {
			t.Errorf("error = %s, want %s", lines[0], part)
		}
	}
}

func TestAChangeThatIsNotAllowedIsRefused(t *testing.T) {
	type outcome struct {
		publish func(t *testing.T, s service, orderID string) (eventID string)
		status  string
	}
	succeeded := outcome{status: "paid", publish: func(t *testing.T, s service, orderID string) string {
		event := paymentSucceeded(orderID)
		s.succeed(t, event)
		return event.EventID.String()
	}}
	failed := outcome{status: "cancelled", publish: func(t *testing.T, s service, orderID string) string {
		event := paymentFailed(orderID)
		s.fail(t, event)
		return event.EventID.String()
	}}
	tests := map[string]struct{ first, then outcome }{
		"a payment fails on a paid order":         {succeeded, failed},
		"a payment succeeds on a cancelled order": {failed, succeeded},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			s := newService(t)
			userID, booked := s.bookedOrder(t)
			test.first.publish(t, s, booked.ID)
			s.close(t)
			later := s.restarted(t)

			eventID := test.then.publish(t, later, booked.ID)
			paid := later.paidOrders(t)

			if status := later.view(t, userID, booked.ID).Status; status != test.first.status {
				t.Errorf("status = %q, want it still %s", status, test.first.status)
			}
			if len(paid) != 0 {
				t.Errorf("published order.paid %+v, want none", paid)
			}
			later.wantLogged(t, `"event_id":"`+eventID+`"`, "not allowed")
		})
	}
}

func TestARepeatedEventChangesNothing(t *testing.T) {
	tests := map[string]struct {
		publish func(t *testing.T, s service, orderID string)
		status  string
		paid    int
	}{
		"payment.succeeded": {func(t *testing.T, s service, orderID string) {
			s.succeed(t, paymentSucceeded(orderID))
		}, "paid", 1},
		"payment.failed": {func(t *testing.T, s service, orderID string) {
			s.fail(t, paymentFailed(orderID))
		}, "cancelled", 0},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			s := newService(t)
			userID, booked := s.bookedOrder(t)
			test.publish(t, s, booked.ID)
			s.close(t)
			later := s.restarted(t)

			test.publish(t, later, booked.ID)
			paid := later.paidOrders(t)

			if status := later.view(t, userID, booked.ID).Status; status != test.status {
				t.Errorf("status = %q, want %s", status, test.status)
			}
			if got := len(s.paidOrders(t)) + len(paid); got != test.paid {
				t.Errorf("published %d order.paid, want %d", got, test.paid)
			}
			if lines := later.errorLines(); len(lines) != 0 {
				t.Errorf("errors = %v, want none", lines)
			}
		})
	}
}

func TestEventsTheBusDuplicatesAreAppliedOnce(t *testing.T) {
	// Every event goes out twice, order.paid included.
	s := newService(t, membus.DuplicateEvery(1))
	userID, booked := s.bookedOrder(t)

	s.succeed(t, paymentSucceeded(booked.ID))
	paid := s.paidOrders(t)

	if status := s.view(t, userID, booked.ID).Status; status != "paid" {
		t.Errorf("status = %q, want paid", status)
	}
	// The two deliveries of one publication.
	if len(paid) != 2 || paid[0].EventID != paid[1].EventID {
		t.Errorf("delivered order.paid %+v, want one event twice", paid)
	}
	if lines := s.errorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

// The bus runs each delivery on a goroutine of its own, so what is published
// together is handled together.
func TestCopiesOfAPaymentHandledAtOnceMoveTheOrderOnce(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	event := paymentSucceeded(booked.ID)

	for range 10 {
		s.succeed(t, event)
	}
	paid := s.paidOrders(t)

	if status := s.view(t, userID, booked.ID).Status; status != "paid" {
		t.Errorf("status = %q, want paid", status)
	}
	if len(paid) != 1 {
		t.Errorf("published %d order.paid, want 1", len(paid))
	}
	if lines := s.errorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

func TestOpposingPaymentsAtOnceApplyOnlyOne(t *testing.T) {
	s := newService(t)
	const orderCount = 20
	userIDs := map[string]uuid.UUID{}
	for range orderCount {
		userID, booked := s.bookedOrder(t)
		userIDs[booked.ID] = userID
	}

	for orderID := range userIDs {
		s.succeed(t, paymentSucceeded(orderID))
		s.fail(t, paymentFailed(orderID))
	}
	announced := map[string]int{}
	for _, event := range s.paidOrders(t) {
		announced[event.OrderID.String()]++
	}

	for orderID, userID := range userIDs {
		status := s.view(t, userID, orderID).Status
		want := map[string]int{"paid": 1, "cancelled": 0}
		if count, known := want[status]; !known || announced[orderID] != count {
			t.Errorf("order %s is %q with %d order.paid", orderID, status, announced[orderID])
		}
	}
	// The loser of each pair is refused.
	if got := len(s.errorLines()); got != orderCount {
		t.Errorf("logged %d errors, want %d", got, orderCount)
	}
}
