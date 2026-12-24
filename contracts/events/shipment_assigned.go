package events

import (
	"time"
	"uuid"
)

const (
	// ShipmentAssignedTopic is where ShipmentAssigned is published.
	ShipmentAssignedTopic = "shipment.assigned"
	// ShipmentAssignedVersion is the version of ShipmentAssigned described here.
	ShipmentAssignedVersion = 1
)

// ShipmentAssigned announces that a driver has taken an order.
type ShipmentAssigned struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
