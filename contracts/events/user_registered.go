// Package events holds the events services publish for one another. Each one is
// versioned, since its readers are deployed on their own schedule.
package events

import (
	"time"
	"uuid"
)

const (
	// UserRegisteredTopic is where UserRegistered is published.
	UserRegisteredTopic = "user.registered"
	// UserRegisteredVersion is the version of UserRegistered described here.
	UserRegisteredVersion = 1
)

// UserRegistered announces a new account.
type UserRegistered struct {
	Version int `json:"version"`
	// EventID identifies this event, so that a reader can tell a duplicate.
	EventID    uuid.UUID `json:"event_id"`
	UserID     uuid.UUID `json:"user_id"`
	Email      string    `json:"email"`
	OccurredAt time.Time `json:"occurred_at"`
}
