package profile

import (
	"context"
	"fmt"
	"uuid"
)

// AddAddress saves an address for the user. It returns an *InvalidAddressError,
// ErrNotFound if they have no profile yet, or ErrAddressLimit.
func (s *Service) AddAddress(ctx context.Context, userID uuid.UUID, fields AddressFields) (Address, error) {
	checked, err := fields.checked()
	if err != nil {
		return Address{}, err
	}
	address := Address{ID: uuid.NewV7(), AddressFields: checked}
	if err := s.repository.AddAddress(ctx, userID, address, maxAddresses); err != nil {
		return Address{}, fmt.Errorf("add address: %w", err)
	}
	return address, nil
}

// Addresses returns the user's addresses, oldest first, or ErrNotFound if they
// have no profile yet.
func (s *Service) Addresses(ctx context.Context, userID uuid.UUID) ([]Address, error) {
	// Without this a user with no profile would look like one with no addresses.
	if _, err := s.Find(ctx, userID); err != nil {
		return nil, err
	}
	addresses, err := s.repository.ListAddresses(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("list addresses: %w", err)
	}
	return addresses, nil
}

// Address returns one of the user's addresses, or ErrAddressNotFound.
func (s *Service) Address(ctx context.Context, userID, addressID uuid.UUID) (Address, error) {
	found, err := s.repository.FindAddress(ctx, userID, addressID)
	if err != nil {
		return Address{}, fmt.Errorf("find address: %w", err)
	}
	return found, nil
}

// EditAddress replaces one of the user's addresses, under the same rules as
// AddAddress. It returns an *InvalidAddressError or ErrAddressNotFound.
func (s *Service) EditAddress(ctx context.Context, userID, addressID uuid.UUID, fields AddressFields) (Address, error) {
	checked, err := fields.checked()
	if err != nil {
		return Address{}, err
	}
	address := Address{ID: addressID, AddressFields: checked}
	if err := s.repository.UpdateAddress(ctx, userID, address); err != nil {
		return Address{}, fmt.Errorf("update address: %w", err)
	}
	return address, nil
}

// DeleteAddress removes one of the user's addresses, or returns
// ErrAddressNotFound.
func (s *Service) DeleteAddress(ctx context.Context, userID, addressID uuid.UUID) error {
	if err := s.repository.DeleteAddress(ctx, userID, addressID); err != nil {
		return fmt.Errorf("delete address: %w", err)
	}
	return nil
}
