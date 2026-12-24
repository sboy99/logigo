// Package profile holds User's rules for profiles. It imports no
// infrastructure.
package profile

import (
	"context"
	"errors"
	"time"
	"uuid"
)

// ErrNotFound reports that the user has no profile. One follows registration
// shortly after, so its text asks the client to try again.
var ErrNotFound = errors.New("not ready yet")

// Profile is what User knows about a registered person.
type Profile struct {
	// UserID is the account's id in Identity.
	UserID    uuid.UUID
	Email     string
	CreatedAt time.Time
}

// Registration is what a new profile is made from.
type Registration struct {
	UserID uuid.UUID
	Email  string
}

// Repository keeps profiles.
type Repository interface {
	// Create saves a profile for the registration. It does nothing, and returns
	// no error, if the user already has one, however closely the calls race.
	Create(ctx context.Context, registration Registration) error
	// Find returns the user's profile, or ErrNotFound.
	Find(ctx context.Context, userID uuid.UUID) (Profile, error)
}
