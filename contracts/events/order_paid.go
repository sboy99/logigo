package events

import (
	"time"
	"uuid"
)

const (
	// OrderPaidTopic is where OrderPaid is published.
	OrderPaidTopic = "order.paid"
	// OrderPaidVersion is the version of OrderPaid described here.
	OrderPaidVersion = 1
)

// OrderPaid announces a paid order, which is ready for a driver.
type OrderPaid struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	Pickup     Address   `json:"pickup"`
	Dropoff    Address   `json:"dropoff"`
	OccurredAt time.Time `json:"occurred_at"`
}

// Address is a place a package is collected from or taken to.
type Address struct {
	Line1 string `json:"line1"`
	// Line2 is optional, so it may be empty.
	Line2      string `json:"line2"`
	City       string `json:"city"`
	PostalCode string `json:"postal_code"`
	// CountryCode is two letters in upper case.
	CountryCode string `json:"country_code"`
}
