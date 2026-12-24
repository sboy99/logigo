// Package consumer handles the events User subscribes to.
package consumer

import (
	"context"
	"errors"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// Subscribe has profiles create a profile for every user.registered.
func Subscribe(subscriber messaging.Subscriber, profiles *profile.Service) error {
	return subscriber.Subscribe(events.UserRegisteredTopic, userRegistered(profiles))
}

// userRegistered returns the handler for user.registered. It refuses an event
// that a profile cannot safely be made from. The bus logs the error it returns,
// naming the event.
func userRegistered(profiles *profile.Service) messaging.Handler {
	return messaging.Versioned(events.UserRegisteredVersion,
		func(ctx context.Context, event events.UserRegistered) error {
			if event.UserID == (uuid.UUID{}) || event.Email == "" {
				return errors.New("unreadable payload: it lacks a user id or an email")
			}
			return profiles.Create(ctx, profile.Registration{UserID: event.UserID, Email: event.Email})
		})
}
