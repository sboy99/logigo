package events

import (
	"time"
	"uuid"
)

const (
	// OrderCreatedTopic is where OrderCreated is published.
	OrderCreatedTopic = "order.created"
	// OrderCreatedVersion is the version of OrderCreated described here.
	OrderCreatedVersion = 1
)

// OrderCreated announces a new delivery booking, which is to be paid for.
type OrderCreated struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	CustomerID uuid.UUID `json:"customer_id"`
	// Amount is in the smallest unit of Currency.
	Amount     int64     `json:"amount"`
	Currency   string    `json:"currency"`
	OccurredAt time.Time `json:"occurred_at"`
}
