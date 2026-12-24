// Package producer tells other services what happens to orders.
package producer

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/orders/internal/order"
)

// Producer implements order.Producer by publishing events.
type Producer struct {
	publisher messaging.Publisher
	logger    *slog.Logger
}

var _ order.Producer = (*Producer)(nil)

// New returns a Producer that publishes on publisher.
func New(publisher messaging.Publisher, logger *slog.Logger) *Producer {
	return &Producer{publisher: publisher, logger: logger}
}

// Created publishes order.created. A failure loses the event and is only logged.
func (p *Producer) Created(ctx context.Context, created order.Order) {
	eventID := uuid.NewV7()
	p.publish(ctx, events.OrderCreatedTopic, eventID, created.ID, events.OrderCreated{
		Version:    events.OrderCreatedVersion,
		EventID:    eventID,
		OrderID:    created.ID,
		CustomerID: created.CustomerID,
		Amount:     created.Amount,
		Currency:   created.Currency,
		OccurredAt: time.Now().UTC(),
	})
}

// Paid publishes order.paid. A failure loses the event and is only logged.
func (p *Producer) Paid(ctx context.Context, paid order.Order) {
	eventID := uuid.NewV7()
	p.publish(ctx, events.OrderPaidTopic, eventID, paid.ID, events.OrderPaid{
		Version:    events.OrderPaidVersion,
		EventID:    eventID,
		OrderID:    paid.ID,
		Pickup:     events.Address(paid.Pickup),
		Dropoff:    events.Address(paid.Dropoff),
		OccurredAt: time.Now().UTC(),
	})
}

func (p *Producer) publish(ctx context.Context, topic string, eventID, orderID uuid.UUID, event any) {
	payload, err := json.Marshal(event)
	if err != nil {
		err = fmt.Errorf("encode: %w", err)
	} else {
		err = p.publisher.Publish(ctx, topic, eventID.String(), payload)
	}
	if err != nil {
		p.logger.ErrorContext(ctx, topic+" not published",
			"order_id", orderID.String(), "error", err)
	}
}
