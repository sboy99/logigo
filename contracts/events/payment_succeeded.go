package events

import (
	"time"
	"uuid"
)

const (
	// PaymentSucceededTopic is where PaymentSucceeded is published.
	PaymentSucceededTopic = "payment.succeeded"
	// PaymentSucceededVersion is the version of PaymentSucceeded described here.
	PaymentSucceededVersion = 1
)

// PaymentSucceeded announces that an order has been paid for.
type PaymentSucceeded struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
