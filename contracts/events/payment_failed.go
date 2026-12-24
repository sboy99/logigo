package events

import (
	"time"
	"uuid"
)

const (
	// PaymentFailedTopic is where PaymentFailed is published.
	PaymentFailedTopic = "payment.failed"
	// PaymentFailedVersion is the version of PaymentFailed described here.
	PaymentFailedVersion = 1
)

// PaymentFailed announces that the payment for an order was declined.
type PaymentFailed struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
