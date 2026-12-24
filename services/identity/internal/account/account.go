// Package account holds Identity's rules for accounts. It imports no
// infrastructure.
package account

import (
	"context"
	"errors"
	"uuid"
)

// ErrEmailTaken reports that another account already has the email.
var ErrEmailTaken = errors.New("email is already registered")

// Account is a registered person.
type Account struct {
	ID           uuid.UUID
	Email        string
	PasswordHash string
}

// Store keeps accounts.
type Store interface {
	// Create saves a new account. It returns ErrEmailTaken if the email belongs
	// to another account, however closely the two calls race.
	Create(ctx context.Context, account Account) error
}

// Announcer tells the rest of the system what happens to accounts.
type Announcer interface {
	// Registered announces a saved account. It returns nothing because the
	// registration stands either way: reporting a failure is the Announcer's job.
	Registered(ctx context.Context, account Account)
}
