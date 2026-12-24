package orders_test

import (
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/sboy99/logigo/platform/messaging/membus"
)

// restarted builds Orders again on the same database, with a bus that is still
// open, so that a test can publish after waiting for the deliveries before.
func (s service) restarted(t *testing.T, options ...membus.Option) service {
	t.Helper()

	again := serveOn(t, s.db, s.key, s.addresses, options...)
	again.addresses = s.addresses
	return again
}

// wantLogged checks that exactly one error was logged, holding every part.
func (s service) wantLogged(t *testing.T, parts ...string) {
	t.Helper()

	lines := s.logs.ErrorLines()
	if len(lines) != 1 {
		t.Fatalf("errors = %v, want one", lines)
	}
	for _, part := range parts {
		if !strings.Contains(lines[0], part) {
			t.Errorf("error = %s, want %s", lines[0], part)
		}
	}
}

// arrivals publishes each event Orders reacts to about an order, and returns the
// event's id.
var arrivals = map[string]func(t *testing.T, s service, orderID string) string{
	"payment.succeeded": func(t *testing.T, s service, orderID string) string {
		event := paymentSucceeded(orderID)
		s.succeed(t, event)
		return event.EventID.String()
	},
	"payment.failed": func(t *testing.T, s service, orderID string) string {
		event := paymentFailed(orderID)
		s.fail(t, event)
		return event.EventID.String()
	},
	"shipment.assigned": func(t *testing.T, s service, orderID string) string {
		event := shipmentAssigned(orderID)
		s.assign(t, event)
		return event.EventID.String()
	},
	"shipment.delivered": func(t *testing.T, s service, orderID string) string {
		event := shipmentDelivered(orderID)
		s.deliver(t, event)
		return event.EventID.String()
	},
	"shipment.failed": func(t *testing.T, s service, orderID string) string {
		event := shipmentFailed(orderID)
		s.failShipment(t, event)
		return event.EventID.String()
	},
}

// history is what has happened to an order.
type history struct {
	applied []string
	status  string
	// moves holds the events that are allowed now and where they lead.
	moves map[string]string
}

var histories = map[string]history{
	"a new order": {nil, "pending",
		map[string]string{"payment.succeeded": "paid", "payment.failed": "cancelled"}},
	"a paid order": {[]string{"payment.succeeded"}, "paid",
		map[string]string{"shipment.assigned": "assigned", "shipment.failed": "cancelled"}},
	"an assigned order": {[]string{"payment.succeeded", "shipment.assigned"}, "assigned",
		map[string]string{"shipment.delivered": "delivered"}},
	"a delivered order": {
		[]string{"payment.succeeded", "shipment.assigned", "shipment.delivered"}, "delivered", nil},
	"an order whose payment failed": {[]string{"payment.failed"}, "cancelled", nil},
	"an order that found no driver": {
		[]string{"payment.succeeded", "shipment.failed"}, "cancelled", nil},
}

// Every event arriving at an order with every history. It moves the order as the
// spec's table says, or is a duplicate of one that has, or is refused.
func TestOnlyTheAllowedChangesMoveAnOrder(t *testing.T) {
	for name, past := range histories {
		for event := range arrivals {
			t.Run(event+" for "+name, func(t *testing.T) { wantArrival(t, past, event) })
		}
	}
}

// wantArrival checks what the event does to an order with the history.
func wantArrival(t *testing.T, past history, event string) {
	t.Helper()

	s := newService(t)
	userID, booked := s.bookedOrder(t)
	for _, earlier := range past.applied {
		s = s.after(t, func(s service) { arrivals[earlier](t, s, booked.ID) })
	}
	next, allowed := past.moves[event]
	duplicate := slices.Contains(past.applied, event)

	eventID := arrivals[event](t, s, booked.ID)
	paid := s.paidOrders(t)

	want := past.status
	if allowed {
		want = next
	}
	if status := s.view(t, userID, booked.ID).Status; status != want {
		t.Errorf("status = %q, want %s", status, want)
	}
	if announced := allowed && next == "paid"; announced != (len(paid) == 1) || len(paid) > 1 {
		t.Errorf("published order.paid %+v, want one: %t", paid, announced)
	}
	if !allowed && !duplicate {
		s.wantLogged(t, `"event_id":"`+eventID+`"`, "not allowed")
	} else if lines := s.logs.ErrorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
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
			if lines := later.logs.ErrorLines(); len(lines) != 0 {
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
	if lines := s.logs.ErrorLines(); len(lines) != 0 {
		t.Errorf("errors = %v, want none", lines)
	}
}

func TestShipmentEventsTheBusDuplicatesAreAppliedOnce(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	s = s.after(t, func(s service) { s.succeed(t, paymentSucceeded(booked.ID)) })

	for _, step := range []struct{ event, status string }{
		{"shipment.assigned", "assigned"},
		{"shipment.delivered", "delivered"},
	} {
		twice := s.restarted(t, membus.DuplicateEvery(1))
		arrivals[step.event](t, twice, booked.ID)
		twice.close(t)

		if status := twice.view(t, userID, booked.ID).Status; status != step.status {
			t.Errorf("status = %q, want %s", status, step.status)
		}
		if lines := twice.logs.ErrorLines(); len(lines) != 0 {
			t.Errorf("errors = %v, want none", lines)
		}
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
	if lines := s.logs.ErrorLines(); len(lines) != 0 {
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
	if got := len(s.logs.ErrorLines()); got != orderCount {
		t.Errorf("logged %d errors, want %d", got, orderCount)
	}
}
