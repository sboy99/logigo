// Package postgres keeps orders in Postgres.
package postgres

import (
	"context"
	"errors"
	"uuid"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/services/orders/internal/order"
	"github.com/sboy99/logigo/services/orders/internal/postgres/sqlcgen"
)

// Repository implements order.Repository.
type Repository struct {
	queries *sqlcgen.Queries
}

var _ order.Repository = (*Repository)(nil)

// NewRepository returns a Repository that queries db.
func NewRepository(db *pgxpool.Pool) *Repository {
	return &Repository{queries: sqlcgen.New(db)}
}

// Create saves a new order.
func (r *Repository) Create(ctx context.Context, created order.Order) (order.Order, error) {
	createdAt, err := r.queries.CreateOrder(ctx, sqlcgen.CreateOrderParams{
		ID:                 created.ID,
		CustomerID:         created.CustomerID,
		Status:             string(created.Status),
		PickupLine1:        created.Pickup.Line1,
		PickupLine2:        created.Pickup.Line2,
		PickupCity:         created.Pickup.City,
		PickupPostalCode:   created.Pickup.PostalCode,
		PickupCountryCode:  created.Pickup.CountryCode,
		DropoffLine1:       created.Dropoff.Line1,
		DropoffLine2:       created.Dropoff.Line2,
		DropoffCity:        created.Dropoff.City,
		DropoffPostalCode:  created.Dropoff.PostalCode,
		DropoffCountryCode: created.Dropoff.CountryCode,
		Amount:             created.Amount,
		Currency:           created.Currency,
	})
	if err != nil {
		return order.Order{}, err
	}
	created.CreatedAt = createdAt
	return created, nil
}

// Find returns the customer's order with the id.
func (r *Repository) Find(ctx context.Context, customerID, orderID uuid.UUID) (order.Order, error) {
	row, err := r.queries.FindOrder(ctx, sqlcgen.FindOrderParams{ID: orderID, CustomerID: customerID})
	if errors.Is(err, pgx.ErrNoRows) {
		return order.Order{}, order.ErrNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	return toOrder(row), nil
}

// toOrder turns a row into the Repository's terms.
func toOrder(row sqlcgen.Order) order.Order {
	return order.Order{
		ID:         row.ID,
		CustomerID: row.CustomerID,
		Status:     order.Status(row.Status),
		Pickup: order.Address{
			Line1:       row.PickupLine1,
			Line2:       row.PickupLine2,
			City:        row.PickupCity,
			PostalCode:  row.PickupPostalCode,
			CountryCode: row.PickupCountryCode,
		},
		Dropoff: order.Address{
			Line1:       row.DropoffLine1,
			Line2:       row.DropoffLine2,
			City:        row.DropoffCity,
			PostalCode:  row.DropoffPostalCode,
			CountryCode: row.DropoffCountryCode,
		},
		Amount:    row.Amount,
		Currency:  row.Currency,
		CreatedAt: row.CreatedAt,
	}
}
