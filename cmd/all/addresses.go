package main

import (
	"context"
	"errors"
	"uuid"

	"github.com/sboy99/logigo/services/orders"
	"github.com/sboy99/logigo/services/user"
)

// userAddresses answers Orders' address lookups by calling User in this process.
// It is the only place that knows both, so that neither imports the other.
type userAddresses struct {
	users *user.App
}

var _ orders.AddressLookup = userAddresses{}

// Address returns the user's saved address with the id, in Orders' terms.
func (a userAddresses) Address(ctx context.Context, userID, addressID uuid.UUID) (orders.Address, error) {
	found, err := a.users.Address(ctx, userID, addressID)
	if errors.Is(err, user.ErrAddressNotFound) {
		return orders.Address{}, orders.ErrAddressNotFound
	}
	if err != nil {
		return orders.Address{}, err
	}
	return orders.Address(found), nil
}
