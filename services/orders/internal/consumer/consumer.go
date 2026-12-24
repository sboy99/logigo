// Package consumer handles the events Orders subscribes to.
package consumer

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/orders/internal/order"
)

// handleTimeout bounds the work for one event. The bus's context is never
// cancelled, so without it a stuck database would hold goroutines for ever.
const handleTimeout = 5 * time.Second

// incoming are the topics Orders subscribes to, what each means to it and the
// version of its payload that Orders reads.
var incoming = []struct {
	topic   string
	version int
	event   order.Event
}{
	{events.PaymentSucceededTopic, events.PaymentSucceededVersion, order.EventPaymentSucceeded},
	{events.PaymentFailedTopic, events.PaymentFailedVersion, order.EventPaymentFailed},
	{events.ShipmentAssignedTopic, events.ShipmentAssignedVersion, order.EventShipmentAssigned},
	{events.ShipmentDeliveredTopic, events.ShipmentDeliveredVersion, order.EventShipmentDelivered},
	{events.ShipmentFailedTopic, events.ShipmentFailedVersion, order.EventShipmentFailed},
}

// Subscribe has orders move on for every event Orders reacts to.
func Subscribe(subscriber messaging.Subscriber, orders *order.Service) error {
	for _, subscribed := range incoming {
		handle := handler(orders, subscribed.event, subscribed.version)
		if err := subscriber.Subscribe(subscribed.topic, handle); err != nil {
			return fmt.Errorf("subscribe to %s: %w", subscribed.topic, err)
		}
	}
	return nil
}

// handler returns the handler for one kind of event. The bus logs the error it
// returns, naming the event.
func handler(orders *order.Service, event order.Event, version int) messaging.Handler {
	return func(ctx context.Context, payload []byte) error {
		orderID, err := readOrderID(payload, version)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, handleTimeout)
		defer cancel()
		return orders.Apply(ctx, orderID, event)
	}
}

// readOrderID returns the order an event is about, which is all that Orders
// needs of it.
func readOrderID(payload []byte, version int) (uuid.UUID, error) {
	// The version comes first: another one may give the fields other shapes.
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(payload, &header); err != nil {
		return uuid.UUID{}, fmt.Errorf("unreadable payload: %w", err)
	}
	if header.Version != version {
		return uuid.UUID{}, fmt.Errorf("unsupported version %d", header.Version)
	}
	var body struct {
		OrderID uuid.UUID `json:"order_id"`
	}
	if err := json.Unmarshal(payload, &body); err != nil {
		return uuid.UUID{}, fmt.Errorf("unreadable payload: %w", err)
	}
	if body.OrderID == (uuid.UUID{}) {
		return uuid.UUID{}, errors.New("unreadable payload: it lacks an order id")
	}
	return body.OrderID, nil
}
