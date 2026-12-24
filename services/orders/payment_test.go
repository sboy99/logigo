package orders_test

import (
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
)

// paymentSucceeded is the event Payments publishes once an order is paid for.
func paymentSucceeded(orderID string) events.PaymentSucceeded {
	return events.PaymentSucceeded{
		Version:    events.PaymentSucceededVersion,
		EventID:    uuid.NewV7(),
		OrderID:    uuid.MustParse(orderID),
		OccurredAt: time.Now().UTC(),
	}
}

func (s service) succeed(t *testing.T, event events.PaymentSucceeded) {
	t.Helper()

	s.publish(t, events.PaymentSucceededTopic, event.EventID.String(), []byte(marshal(t, event)))
}

// bookedOrder books a delivery for a new customer.
func (s service) bookedOrder(t *testing.T) (uuid.UUID, order) {
	t.Helper()

	userID := uuid.NewV7()
	return userID, s.book(t, userID, s.addresses.save(userID, home))
}

// view reads the customer's order.
func (s service) view(t *testing.T, userID uuid.UUID, orderID string) order {
	t.Helper()

	got := s.callAs(t, userID, http.MethodGet, "/orders/"+orderID, "")
	return readOrder(t, got, http.StatusOK)
}

func TestASuccessfulPaymentMarksTheOrderPaid(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)

	s.succeed(t, paymentSucceeded(booked.ID))
	s.close(t)

	if got := s.view(t, userID, booked.ID); got.Status != "paid" {
		t.Errorf("status = %q, want paid", got.Status)
	}
}

func TestAPaidOrderIsAnnouncedWithItsAddresses(t *testing.T) {
	s := newService(t)
	_, booked := s.bookedOrder(t)

	s.succeed(t, paymentSucceeded(booked.ID))
	got := s.paidOrders(t)

	if len(got) != 1 {
		t.Fatalf("published %d order.paid, want 1", len(got))
	}
	if got[0].Version != events.OrderPaidVersion || got[0].EventID == (uuid.UUID{}) ||
		got[0].OrderID.String() != booked.ID || got[0].OccurredAt.IsZero() {
		t.Errorf("event = %+v, want version 1 about order %s", got[0], booked.ID)
	}
	pickup := events.Address{Line1: "12 Park Street", Line2: "Flat 3", City: "Kolkata",
		PostalCode: "700016", CountryCode: "IN"}
	to := events.Address{Line1: "5 Camac Street", City: "Kolkata", PostalCode: "700017",
		CountryCode: "IN"}
	if got[0].Pickup != pickup || got[0].Dropoff != to {
		t.Errorf("addresses = %+v to %+v, want %+v to %+v", got[0].Pickup, got[0].Dropoff, pickup, to)
	}
}

// paymentFailed is the event Payments publishes when a charge is declined.
func paymentFailed(orderID string) events.PaymentFailed {
	return events.PaymentFailed{
		Version:    events.PaymentFailedVersion,
		EventID:    uuid.NewV7(),
		OrderID:    uuid.MustParse(orderID),
		OccurredAt: time.Now().UTC(),
	}
}

func (s service) fail(t *testing.T, event events.PaymentFailed) {
	t.Helper()

	s.publish(t, events.PaymentFailedTopic, event.EventID.String(), []byte(marshal(t, event)))
}

func TestAFailedPaymentCancelsTheOrder(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)

	s.fail(t, paymentFailed(booked.ID))
	got := s.paidOrders(t)

	if status := s.view(t, userID, booked.ID).Status; status != "cancelled" {
		t.Errorf("status = %q, want cancelled", status)
	}
	if len(got) != 0 {
		t.Errorf("published order.paid %+v, want none", got)
	}
}
