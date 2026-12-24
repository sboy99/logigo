// Package order holds Orders' rules for delivery bookings. It imports no
// infrastructure.
package order

import (
	"context"
	"errors"
	"time"
	"uuid"
)

// Status is how far a delivery has got.
type Status string

// StatusPending is a new order's status: it is not yet paid for.
const StatusPending Status = "pending"

// The fixed delivery fee, in the smallest unit of its currency.
const (
	deliveryFee         = 5000
	deliveryFeeCurrency = "INR"
)

// Order is a booked delivery.
type Order struct {
	ID         uuid.UUID
	CustomerID uuid.UUID
	Status     Status
	// Pickup and Dropoff are copies, so that a later change to a saved address
	// leaves the order as it was booked.
	Pickup  Address
	Dropoff Address
	// Amount is in the smallest unit of Currency.
	Amount    int64
	Currency  string
	CreatedAt time.Time
	// IdempotencyKey is the key the order was booked with, unique among the
	// customer's orders.
	IdempotencyKey string
	// PickupAddressID is the saved address Pickup was copied from.
	PickupAddressID uuid.UUID
}

// The ways a use case can be refused. Their text is shown to the person.
var (
	ErrNotFound        = errors.New("order not found")
	ErrAddressNotFound = errors.New("pickup address not found")
	ErrKeyReused       = errors.New("Idempotency-Key was already used for a different booking")
)

// AddressLookup finds the addresses customers have saved.
type AddressLookup interface {
	// Address returns the user's saved address with the id, or
	// ErrAddressNotFound, also when the id is another user's.
	Address(ctx context.Context, userID, addressID uuid.UUID) (Address, error)
}

// ErrKeyTaken is how a Repository reports that the customer has an order with
// the key already.
var ErrKeyTaken = errors.New("idempotency key taken")

// Repository keeps orders.
type Repository interface {
	// Create saves a new order and returns it as saved, or ErrKeyTaken. Of two
	// made at once with one key, only one is saved.
	Create(ctx context.Context, order Order) (Order, error)
	// Find returns the customer's order with the id, or ErrNotFound, also when
	// the id is another customer's.
	Find(ctx context.Context, customerID, orderID uuid.UUID) (Order, error)
	// Apply asks next for the status that follows the order's, and saves it
	// together with a record that the event moved the order. Nothing else can
	// change the order in between. It returns the order as saved.
	//
	// If the event is already recorded, it changes nothing and reports false. It
	// returns ErrNotFound if there is no order with the id, and the error of
	// next, which leaves the order unchanged.
	Apply(ctx context.Context, orderID uuid.UUID, event Event,
		next func(Status) (Status, error)) (moved Order, applied bool, err error)
	// FindByKey returns the order the customer booked with the key, or
	// ErrNotFound.
	FindByKey(ctx context.Context, customerID uuid.UUID, key string) (Order, error)
}

// Producer tells other services what happens to orders.
type Producer interface {
	// Created announces a saved order. It has nothing to report: the order
	// stands whether or not anyone hears of it.
	Created(ctx context.Context, order Order)
	// Paid announces an order that is now paid for. It too has nothing to
	// report.
	Paid(ctx context.Context, order Order)
}
