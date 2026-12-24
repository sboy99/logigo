package order

import (
	"context"
	"fmt"
	"time"
	"uuid"
)

// lookupTimeout bounds asking for an address, so that bookings do not pile up
// when the one asked is stuck.
const lookupTimeout = 3 * time.Second

// Service carries out what can be done with an order.
type Service struct {
	repository Repository
	producer   Producer
	addresses  AddressLookup
}

// NewService returns a Service that keeps orders in repository.
func NewService(repository Repository, producer Producer, addresses AddressLookup) *Service {
	return &Service{repository: repository, producer: producer, addresses: addresses}
}

// Booking is what a customer says to book a delivery.
type Booking struct {
	PickupAddressID uuid.UUID
	Dropoff         Address
}

// Book books a delivery for the customer. It returns an *InvalidAddressError for
// the drop-off address, or ErrAddressNotFound for the pickup address.
func (s *Service) Book(ctx context.Context, customerID uuid.UUID, booking Booking) (Order, error) {
	dropoff, err := booking.Dropoff.checked()
	if err != nil {
		return Order{}, err
	}
	pickup, err := s.pickup(ctx, customerID, booking.PickupAddressID)
	if err != nil {
		return Order{}, fmt.Errorf("look up the pickup address: %w", err)
	}
	saved, err := s.repository.Create(ctx, Order{
		ID:         uuid.NewV7(),
		CustomerID: customerID,
		Status:     StatusPending,
		Pickup:     pickup,
		Dropoff:    dropoff,
		Amount:     deliveryFee,
		Currency:   deliveryFeeCurrency,
	})
	if err != nil {
		return Order{}, fmt.Errorf("create order: %w", err)
	}
	s.producer.Created(ctx, saved)
	return saved, nil
}

func (s *Service) pickup(ctx context.Context, customerID, addressID uuid.UUID) (Address, error) {
	ctx, cancel := context.WithTimeout(ctx, lookupTimeout)
	defer cancel()
	return s.addresses.Address(ctx, customerID, addressID)
}

// Find returns the customer's order, or ErrNotFound.
func (s *Service) Find(ctx context.Context, customerID, orderID uuid.UUID) (Order, error) {
	found, err := s.repository.Find(ctx, customerID, orderID)
	if err != nil {
		return Order{}, fmt.Errorf("find order: %w", err)
	}
	return found, nil
}

// Apply moves the order on for an event, and announces an order that this has
// paid for. An event already applied to the order changes nothing. It returns
// ErrNotFound, or a *NotAllowedError for an event the order's status does not
// allow.
func (s *Service) Apply(ctx context.Context, orderID uuid.UUID, event Event) error {
	moved, applied, err := s.repository.Apply(ctx, orderID, event, func(current Status) (Status, error) {
		return current.after(event)
	})
	if err != nil {
		return fmt.Errorf("apply %s to order %s: %w", event, orderID, err)
	}
	if applied && moved.Status == StatusPaid {
		s.producer.Paid(ctx, moved)
	}
	return nil
}
