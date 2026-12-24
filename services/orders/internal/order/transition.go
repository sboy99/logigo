package order

import "fmt"

// Event is something that happens elsewhere and moves an order on.
type Event string

// The events Orders reacts to.
const (
	EventPaymentSucceeded  Event = "payment.succeeded"
	EventPaymentFailed     Event = "payment.failed"
	EventShipmentAssigned  Event = "shipment.assigned"
	EventShipmentDelivered Event = "shipment.delivered"
	EventShipmentFailed    Event = "shipment.failed"
)

// The statuses an order moves to.
const (
	StatusPaid      Status = "paid"
	StatusCancelled Status = "cancelled"
	StatusAssigned  Status = "assigned"
	StatusDelivered Status = "delivered"
)

// change is an event arriving at an order in a status.
type change struct {
	from  Status
	event Event
}

// transitions holds every change that is allowed and the status it leads to.
var transitions = map[change]Status{
	{StatusPending, EventPaymentSucceeded}:   StatusPaid,
	{StatusPending, EventPaymentFailed}:      StatusCancelled,
	{StatusPaid, EventShipmentAssigned}:      StatusAssigned,
	{StatusAssigned, EventShipmentDelivered}: StatusDelivered,
	{StatusPaid, EventShipmentFailed}:        StatusCancelled,
}

// NotAllowedError reports an event that cannot happen to an order in its status.
type NotAllowedError struct {
	Status Status
	Event  Event
}

func (e *NotAllowedError) Error() string {
	return fmt.Sprintf("%s is not allowed for a %s order", e.Event, e.Status)
}

// after returns the status the event leads to, or a *NotAllowedError.
func (s Status) after(event Event) (Status, error) {
	next, allowed := transitions[change{s, event}]
	if !allowed {
		return "", &NotAllowedError{Status: s, Event: event}
	}
	return next, nil
}
