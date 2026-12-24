package postgres

import (
	"context"
	"errors"
	"fmt"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/sboy99/logigo/services/user/internal/postgres/sqlcgen"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// AddAddress saves an address for the user, who may have limit of them.
func (r *Repository) AddAddress(ctx context.Context, userID uuid.UUID, address profile.Address, limit int) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		queries := r.queries.WithTx(tx)

		// Without the lock, calls running at once would all count the addresses
		// there were before any of them added one.
		_, err := queries.LockProfile(ctx, userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return profile.ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("lock the profile: %w", err)
		}
		count, err := queries.CountAddresses(ctx, userID)
		if err != nil {
			return fmt.Errorf("count the addresses: %w", err)
		}
		if count >= int64(limit) {
			return profile.ErrAddressLimit
		}
		return queries.CreateAddress(ctx, sqlcgen.CreateAddressParams{
			ID:          address.ID,
			UserID:      userID,
			Label:       address.Label,
			Line1:       address.Line1,
			Line2:       address.Line2,
			City:        address.City,
			PostalCode:  address.PostalCode,
			CountryCode: address.CountryCode,
		})
	})
}

// ListAddresses returns the user's addresses, oldest first.
func (r *Repository) ListAddresses(ctx context.Context, userID uuid.UUID) ([]profile.Address, error) {
	rows, err := r.queries.ListAddresses(ctx, userID)
	if err != nil {
		return nil, err
	}
	addresses := make([]profile.Address, 0, len(rows))
	for _, row := range rows {
		addresses = append(addresses, toAddress(sqlcgen.FindAddressRow(row)))
	}
	return addresses, nil
}

// FindAddress returns the user's address with the id.
func (r *Repository) FindAddress(ctx context.Context, userID, addressID uuid.UUID) (profile.Address, error) {
	row, err := r.queries.FindAddress(ctx, sqlcgen.FindAddressParams{ID: addressID, UserID: userID})
	if errors.Is(err, pgx.ErrNoRows) {
		return profile.Address{}, profile.ErrAddressNotFound
	}
	if err != nil {
		return profile.Address{}, err
	}
	return toAddress(row), nil
}

// UpdateAddress replaces the fields of the user's address that has its id.
func (r *Repository) UpdateAddress(ctx context.Context, userID uuid.UUID, address profile.Address) error {
	return addressChanged(r.queries.UpdateAddress(ctx, sqlcgen.UpdateAddressParams{
		ID:          address.ID,
		UserID:      userID,
		Label:       address.Label,
		Line1:       address.Line1,
		Line2:       address.Line2,
		City:        address.City,
		PostalCode:  address.PostalCode,
		CountryCode: address.CountryCode,
	}))
}

// DeleteAddress removes the user's address with the id.
func (r *Repository) DeleteAddress(ctx context.Context, userID, addressID uuid.UUID) error {
	return addressChanged(r.queries.DeleteAddress(ctx, sqlcgen.DeleteAddressParams{ID: addressID, UserID: userID}))
}

// addressChanged takes the result of a statement that changes one of a user's
// addresses. Changing no row means they have no such address.
func addressChanged(rows int64, err error) error {
	if err != nil {
		return err
	}
	if rows == 0 {
		return profile.ErrAddressNotFound
	}
	return nil
}

// toAddress turns a row into the Repository's terms. The queries select the same
// columns, so their rows convert to one another.
func toAddress(row sqlcgen.FindAddressRow) profile.Address {
	return profile.Address{ID: row.ID, AddressFields: profile.AddressFields{
		Label:       row.Label,
		Line1:       row.Line1,
		Line2:       row.Line2,
		City:        row.City,
		PostalCode:  row.PostalCode,
		CountryCode: row.CountryCode,
	}}
}
