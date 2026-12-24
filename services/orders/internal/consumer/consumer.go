// Package consumer handles the events Orders subscribes to.
package consumer

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/orders/internal/order"
)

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

// about is all that Orders needs of an event: the order it happened to.
type about struct {
	OrderID uuid.UUID `json:"order_id"`
}

// handler returns the handler for one kind of event. The bus logs the error it
// returns, naming the event.
func handler(orders *order.Service, event order.Event, version int) messaging.Handler {
	return messaging.Versioned(version, func(ctx context.Context, payload about) error {
		if payload.OrderID == (uuid.UUID{}) {
			return errors.New("unreadable payload: it lacks an order id")
		}
		return orders.Apply(ctx, payload.OrderID, event)
	})
}
