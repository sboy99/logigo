// Package consumer handles the events User subscribes to.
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
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// handleTimeout bounds the database work for one event. The bus's context is
// never cancelled, so without it a stuck database would hold goroutines for ever.
const handleTimeout = 5 * time.Second

// Subscribe has profiles create a profile for every user.registered.
func Subscribe(subscriber messaging.Subscriber, profiles *profile.Service) error {
	return subscriber.Subscribe(events.UserRegisteredTopic, userRegistered(profiles))
}

// userRegistered returns the handler for user.registered. The bus logs the error
// it returns, naming the event.
func userRegistered(profiles *profile.Service) messaging.Handler {
	return func(ctx context.Context, payload []byte) error {
		registration, err := readRegistration(payload)
		if err != nil {
			return err
		}
		ctx, cancel := context.WithTimeout(ctx, handleTimeout)
		defer cancel()
		return profiles.Create(ctx, registration)
	}
}

// readRegistration returns what a user.registered payload says, refusing one
// that a profile cannot safely be made from.
func readRegistration(payload []byte) (profile.Registration, error) {
	// The version comes first: another one may give the fields other shapes.
	var header struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(payload, &header); err != nil {
		return profile.Registration{}, fmt.Errorf("unreadable payload: %w", err)
	}
	if header.Version != events.UserRegisteredVersion {
		return profile.Registration{}, fmt.Errorf("unsupported version %d", header.Version)
	}
	var event events.UserRegistered
	if err := json.Unmarshal(payload, &event); err != nil {
		return profile.Registration{}, fmt.Errorf("unreadable payload: %w", err)
	}
	if event.UserID == (uuid.UUID{}) || event.Email == "" {
		return profile.Registration{}, errors.New("unreadable payload: it lacks a user id or an email")
	}
	return profile.Registration{UserID: event.UserID, Email: event.Email}, nil
}
