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
	if err := p.publishCreated(ctx, created); err != nil {
		p.logger.ErrorContext(ctx, "order.created not published",
			"order_id", created.ID.String(), "error", err)
	}
}

func (p *Producer) publishCreated(ctx context.Context, created order.Order) error {
	eventID := uuid.NewV7()
	payload, err := json.Marshal(events.OrderCreated{
		Version:    events.OrderCreatedVersion,
		EventID:    eventID,
		OrderID:    created.ID,
		CustomerID: created.CustomerID,
		Amount:     created.Amount,
		Currency:   created.Currency,
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	return p.publisher.Publish(ctx, events.OrderCreatedTopic, eventID.String(), payload)
}
