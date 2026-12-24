package order

import (
	"context"
	"errors"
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
	// IdempotencyKey is the same when the customer sends this booking again.
	IdempotencyKey  string
	PickupAddressID uuid.UUID
	Dropoff         Address
}

// Book books a delivery for the customer. A repeat of an earlier booking, with
// its key, books nothing: Book returns that order as it is now and reports that
// it is not new. It returns an *InvalidAddressError for the drop-off address,
// ErrAddressNotFound for the pickup address, or ErrKeyReused.
func (s *Service) Book(ctx context.Context, customerID uuid.UUID, booking Booking) (booked Order, isNew bool, err error) {
	booking.Dropoff, err = booking.Dropoff.checked()
	if err != nil {
		return Order{}, false, err
	}
	// Before the address is looked up, which may have been deleted since.
	booked, err = s.bookedUnderKey(ctx, customerID, booking)
	if !errors.Is(err, ErrNotFound) {
		return booked, false, err
	}
	booked, createErr := s.create(ctx, customerID, booking)
	if createErr == nil {
		return booked, true, nil
	}
	// The same booking, sent at the same moment, may have been saved since. That
	// can show as any failure here, so the key is looked up whichever it was.
	booked, err = s.bookedUnderKey(ctx, customerID, booking)
	if err == nil || errors.Is(err, ErrKeyReused) {
		return booked, false, err
	}
	return Order{}, false, createErr
}

// bookedUnderKey returns the order already booked with the booking's key. It
// returns ErrNotFound if there is none, or ErrKeyReused if the booking asks for
// something else.
func (s *Service) bookedUnderKey(ctx context.Context, customerID uuid.UUID, booking Booking) (Order, error) {
	first, err := s.repository.FindByKey(ctx, customerID, booking.IdempotencyKey)
	if err != nil {
		return Order{}, fmt.Errorf("find an earlier booking: %w", err)
	}
	if first.PickupAddressID != booking.PickupAddressID || first.Dropoff != booking.Dropoff {
		return Order{}, ErrKeyReused
	}
	return first, nil
}

// create saves and announces the order for a booking whose drop-off is checked.
func (s *Service) create(ctx context.Context, customerID uuid.UUID, booking Booking) (Order, error) {
	pickup, err := s.pickup(ctx, customerID, booking.PickupAddressID)
	if err != nil {
		return Order{}, fmt.Errorf("look up the pickup address: %w", err)
	}
	saved, err := s.repository.Create(ctx, Order{
		ID:              uuid.NewV7(),
		CustomerID:      customerID,
		Status:          StatusPending,
		Pickup:          pickup,
		Dropoff:         booking.Dropoff,
		Amount:          deliveryFee,
		Currency:        deliveryFeeCurrency,
		IdempotencyKey:  booking.IdempotencyKey,
		PickupAddressID: booking.PickupAddressID,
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
