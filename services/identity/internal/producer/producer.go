// Package producer tells other services what happens to Identity's accounts.
package producer

import (
	"context"
	"log/slog"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// Producer implements account.Producer by publishing events.
type Producer struct {
	publisher messaging.Publisher
	logger    *slog.Logger
}

var _ account.Producer = (*Producer)(nil)

// New returns a Producer that publishes on publisher.
func New(publisher messaging.Publisher, logger *slog.Logger) *Producer {
	return &Producer{publisher: publisher, logger: logger}
}

// Registered publishes user.registered. A failure loses the event and is only
// logged.
func (p *Producer) Registered(ctx context.Context, registered account.Account) {
	eventID := uuid.NewV7()
	messaging.PublishJSON(ctx, p.publisher, p.logger, events.UserRegisteredTopic, eventID.String(),
		events.UserRegistered{
			Version:    events.UserRegisteredVersion,
			EventID:    eventID,
			UserID:     registered.ID,
			Email:      registered.Email,
			OccurredAt: time.Now().UTC(),
		}, slog.String("user_id", registered.ID.String()))
}
