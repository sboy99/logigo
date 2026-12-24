package orders_test

import (
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
)

// shipmentAssigned is the event Logistics publishes once a driver takes an
// order.
func shipmentAssigned(orderID string) events.ShipmentAssigned {
	return events.ShipmentAssigned{
		Version:    events.ShipmentAssignedVersion,
		EventID:    uuid.NewV7(),
		OrderID:    uuid.MustParse(orderID),
		OccurredAt: time.Now().UTC(),
	}
}

func (s service) assign(t *testing.T, event events.ShipmentAssigned) {
	t.Helper()

	s.publish(t, events.ShipmentAssignedTopic, event.EventID.String(), []byte(marshal(t, event)))
}

// after publishes an event and waits for it to be handled, then returns Orders
// built again, so that the next event cannot overtake it.
func (s service) after(t *testing.T, publish func(service)) service {
	t.Helper()

	publish(s)
	s.close(t)
	return s.restarted(t)
}

func TestADriverTakingAPaidOrderMarksItAssigned(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	s = s.after(t, func(s service) { s.succeed(t, paymentSucceeded(booked.ID)) })

	s.assign(t, shipmentAssigned(booked.ID))
	s.close(t)

	if got := s.view(t, userID, booked.ID); got.Status != "assigned" {
		t.Errorf("status = %q, want assigned", got.Status)
	}
}

// shipmentDelivered is the event Logistics publishes once a package arrives.
func shipmentDelivered(orderID string) events.ShipmentDelivered {
	return events.ShipmentDelivered{
		Version:    events.ShipmentDeliveredVersion,
		EventID:    uuid.NewV7(),
		OrderID:    uuid.MustParse(orderID),
		OccurredAt: time.Now().UTC(),
	}
}

func (s service) deliver(t *testing.T, event events.ShipmentDelivered) {
	t.Helper()

	s.publish(t, events.ShipmentDeliveredTopic, event.EventID.String(), []byte(marshal(t, event)))
}

func TestADeliveredPackageMarksAnAssignedOrderDelivered(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	s = s.after(t, func(s service) { s.succeed(t, paymentSucceeded(booked.ID)) })
	s = s.after(t, func(s service) { s.assign(t, shipmentAssigned(booked.ID)) })

	s.deliver(t, shipmentDelivered(booked.ID))
	s.close(t)

	if got := s.view(t, userID, booked.ID); got.Status != "delivered" {
		t.Errorf("status = %q, want delivered", got.Status)
	}
}

// shipmentFailed is the event Logistics publishes when it finds no driver.
func shipmentFailed(orderID string) events.ShipmentFailed {
	return events.ShipmentFailed{
		Version:    events.ShipmentFailedVersion,
		EventID:    uuid.NewV7(),
		OrderID:    uuid.MustParse(orderID),
		OccurredAt: time.Now().UTC(),
	}
}

func (s service) failShipment(t *testing.T, event events.ShipmentFailed) {
	t.Helper()

	s.publish(t, events.ShipmentFailedTopic, event.EventID.String(), []byte(marshal(t, event)))
}

func TestAPaidOrderWithNoDriverIsCancelled(t *testing.T) {
	s := newService(t)
	userID, booked := s.bookedOrder(t)
	s = s.after(t, func(s service) { s.succeed(t, paymentSucceeded(booked.ID)) })

	s.failShipment(t, shipmentFailed(booked.ID))
	s.close(t)

	if got := s.view(t, userID, booked.ID); got.Status != "cancelled" {
		t.Errorf("status = %q, want cancelled", got.Status)
	}
}
