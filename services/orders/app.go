// Package orders is the service that owns delivery bookings.
package orders

import (
	"context"
	"crypto/ed25519"
	"embed"
	"errors"
	"fmt"
	"log/slog"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/migrate"
	"github.com/sboy99/logigo/services/orders/internal/consumer"
	"github.com/sboy99/logigo/services/orders/internal/httpapi"
	"github.com/sboy99/logigo/services/orders/internal/order"
	"github.com/sboy99/logigo/services/orders/internal/postgres"
	"github.com/sboy99/logigo/services/orders/internal/producer"
)

//go:embed migrations/*.sql
var migrations embed.FS

// AddressLookup is how Orders asks for the addresses customers have saved. The
// program that runs Orders implements it.
type AddressLookup = order.AddressLookup

// Address is what an AddressLookup returns.
type Address = order.Address

// ErrAddressNotFound is what an AddressLookup returns when the user has no
// address with the id.
var ErrAddressNotFound = order.ErrAddressNotFound

// Deps is what Orders needs from the program that runs it.
type Deps struct {
	// DB is a pool on Orders' own database. The caller closes it.
	DB *pgxpool.Pool
	// Publisher carries the events Orders announces.
	Publisher messaging.Publisher
	// Subscriber delivers the events Orders reacts to.
	Subscriber messaging.Subscriber
	Addresses  AddressLookup
	// VerificationKey checks login tokens. Orders cannot make them.
	VerificationKey ed25519.PublicKey
	Logger          *slog.Logger
}

// App is a running Orders service.
type App struct {
	handler *httpapi.Handler
}

// New applies Orders' migrations to the database, subscribes to the events
// Orders reacts to and returns the service. ctx bounds that startup work only.
func New(ctx context.Context, deps Deps) (*App, error) {
	if err := deps.DB.Ping(ctx); err != nil {
		return nil, fmt.Errorf("connect to the orders database: %w", err)
	}
	// Without a key of this length every token would be refused.
	if len(deps.VerificationKey) != ed25519.PublicKeySize {
		return nil, errors.New("the verification key is not an Ed25519 public key")
	}
	if err := migrate.Up(ctx, deps.DB, migrations, deps.Logger); err != nil {
		return nil, fmt.Errorf("migrate the orders database: %w", err)
	}
	service := order.NewService(postgres.NewRepository(deps.DB),
		producer.New(deps.Publisher, deps.Logger), deps.Addresses)
	if err := consumer.Subscribe(deps.Subscriber, service); err != nil {
		return nil, fmt.Errorf("subscribe to events: %w", err)
	}
	return &App{handler: httpapi.NewHandler(service, deps.VerificationKey, deps.Logger)}, nil
}

// Routes adds Orders' HTTP routes to router.
func (a *App) Routes(router chi.Router) {
	a.handler.Routes(router)
}
