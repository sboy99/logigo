package main

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// databases holds a pool on each service's own database.
type databases struct {
	identity *pgxpool.Pool
	user     *pgxpool.Pool
	orders   *pgxpool.Pool
}

// openDatabases returns the pools, which the caller closes. On an error, which
// names the setting at fault, none is left open.
func openDatabases(ctx context.Context, cfg settings) (databases, error) {
	identityDB, err := pgxpool.New(ctx, cfg.identityDatabaseURL)
	if err != nil {
		return databases{}, fmt.Errorf("invalid %s: %w", identityDatabaseURLVar, err)
	}
	userDB, err := pgxpool.New(ctx, cfg.userDatabaseURL)
	if err != nil {
		identityDB.Close()
		return databases{}, fmt.Errorf("invalid %s: %w", userDatabaseURLVar, err)
	}
	ordersDB, err := pgxpool.New(ctx, cfg.ordersDatabaseURL)
	if err != nil {
		userDB.Close()
		identityDB.Close()
		return databases{}, fmt.Errorf("invalid %s: %w", ordersDatabaseURLVar, err)
	}
	return databases{identity: identityDB, user: userDB, orders: ordersDB}, nil
}

func (d databases) close() {
	d.orders.Close()
	d.user.Close()
	d.identity.Close()
}
