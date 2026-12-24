package events

import (
	"time"
	"uuid"
)

const (
	// ShipmentDeliveredTopic is where ShipmentDelivered is published.
	ShipmentDeliveredTopic = "shipment.delivered"
	// ShipmentDeliveredVersion is the version of ShipmentDelivered described
	// here.
	ShipmentDeliveredVersion = 1
)

// ShipmentDelivered announces that the package of an order has arrived.
type ShipmentDelivered struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	OrderID    uuid.UUID `json:"order_id"`
	OccurredAt time.Time `json:"occurred_at"`
}
