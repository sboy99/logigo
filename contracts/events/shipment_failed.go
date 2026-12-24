package events

import (
	"time"
	"uuid"
)

const (
	// ShipmentFailedTopic is where ShipmentFailed is published.
	ShipmentFailedTopic = "shipment.failed"
	// ShipmentFailedVersion is the version of ShipmentFailed described here.
	ShipmentFailedVersion = 1
)

// ShipmentFailed announces that no driver could be found for an order.
type ShipmentFailed struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
