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

// Repository keeps profiles and their addresses.
type Repository interface {
	// Create saves a profile for the registration. It does nothing, and returns
	// no error, if the user already has one, however closely the calls race.
	Create(ctx context.Context, registration Registration) error
	// Find returns the user's profile, or ErrNotFound.
	Find(ctx context.Context, userID uuid.UUID) (Profile, error)

	// AddAddress saves an address for the user. It returns ErrNotFound if they
	// have no profile, and ErrAddressLimit if they already have limit addresses,
	// however closely the calls race.
	AddAddress(ctx context.Context, userID uuid.UUID, address Address, limit int) error
	// ListAddresses returns the user's addresses, oldest first.
	ListAddresses(ctx context.Context, userID uuid.UUID) ([]Address, error)
	// FindAddress returns the user's address with the id, or ErrAddressNotFound,
	// also when the id is another user's.
	FindAddress(ctx context.Context, userID, addressID uuid.UUID) (Address, error)
	// UpdateAddress replaces the fields of the user's address that has address's
	// id. It returns ErrAddressNotFound, also when the id is another user's.
	UpdateAddress(ctx context.Context, userID uuid.UUID, address Address) error
	// DeleteAddress removes the user's address with the id. It returns
	// ErrAddressNotFound, also when the id is another user's.
	DeleteAddress(ctx context.Context, userID, addressID uuid.UUID) error
}
