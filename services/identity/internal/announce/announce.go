// Package announce tells other services what happens to Identity's accounts.
package announce

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// Announcer implements account.Announcer by publishing events.
type Announcer struct {
	publisher messaging.Publisher
	logger    *slog.Logger
}

var _ account.Announcer = (*Announcer)(nil)

// New returns an Announcer that publishes on publisher.
func New(publisher messaging.Publisher, logger *slog.Logger) *Announcer {
	return &Announcer{publisher: publisher, logger: logger}
}

// Registered publishes user.registered. A failure loses the event and is only
// logged.
func (a *Announcer) Registered(ctx context.Context, registered account.Account) {
	if err := a.publishRegistered(ctx, registered); err != nil {
		a.logger.ErrorContext(ctx, "user.registered not published",
			"user_id", registered.ID.String(), "error", err)
	}
}

func (a *Announcer) publishRegistered(ctx context.Context, registered account.Account) error {
	eventID := uuid.NewV7()
	payload, err := json.Marshal(events.UserRegistered{
		Version:    events.UserRegisteredVersion,
		EventID:    eventID,
		UserID:     registered.ID,
		Email:      registered.Email,
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		return fmt.Errorf("encode: %w", err)
	}
	return a.publisher.Publish(ctx, events.UserRegisteredTopic, eventID.String(), payload)
}
