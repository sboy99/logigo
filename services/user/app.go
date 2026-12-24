// Package user is the service that owns profiles.
package user

import (
	"context"
	"crypto/ed25519"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/migrate"
	"github.com/sboy99/logigo/services/user/internal/consumer"
	"github.com/sboy99/logigo/services/user/internal/httpapi"
	"github.com/sboy99/logigo/services/user/internal/postgres"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

//go:embed migrations/*.sql
var migrations embed.FS

// ErrAddressNotFound reports that the user has no address with the id.
var ErrAddressNotFound = profile.ErrAddressNotFound

// Address is a saved address, as other services see it.
type Address struct {
	Line1 string
	// Line2 is optional, so it may be empty.
	Line2      string
	City       string
	PostalCode string
	// CountryCode is two letters in upper case.
	CountryCode string
}

// Deps is what User needs from the program that runs it.
type Deps struct {
	// DB is a pool on User's own database. The caller closes it.
	DB *pgxpool.Pool
	// Subscriber delivers the events User reacts to.
	Subscriber messaging.Subscriber
	Logger     *slog.Logger
	// VerificationKey checks login tokens. User cannot make them.
	VerificationKey ed25519.PublicKey
}

// App is a running User service.
type App struct {
	profiles *profile.Service
	handler  *httpapi.Handler
}

// New applies User's migrations to the database, subscribes to the events User
// reacts to and returns the service. ctx bounds that startup work only.
func New(ctx context.Context, deps Deps) (*App, error) {
	if err := deps.DB.Ping(ctx); err != nil {
		return nil, fmt.Errorf("connect to the user database: %w", err)
	}
	// Without a key of this length every token would be refused.
	if len(deps.VerificationKey) != ed25519.PublicKeySize {
		return nil, errors.New("the verification key is not an Ed25519 public key")
	}
	if err := migrate.Up(ctx, deps.DB, migrations, deps.Logger); err != nil {
		return nil, fmt.Errorf("migrate the user database: %w", err)
	}
	profiles := profile.NewService(postgres.NewRepository(deps.DB))
	if err := consumer.Subscribe(deps.Subscriber, profiles); err != nil {
		return nil, fmt.Errorf("subscribe to events: %w", err)
	}
	return &App{profiles: profiles,
		handler: httpapi.NewHandler(profiles, deps.VerificationKey, deps.Logger)}, nil
}

// Routes adds User's HTTP routes to router.
func (a *App) Routes(router chi.Router) {
	a.handler.Routes(router)
}

// Address returns the user's saved address with the id. It returns
// ErrAddressNotFound if there is none, also when the id is another user's or the
// user has no profile yet.
func (a *App) Address(ctx context.Context, userID, addressID uuid.UUID) (Address, error) {
	found, err := a.profiles.Address(ctx, userID, addressID)
	if err != nil {
		return Address{}, err
	}
	return Address{
		Line1:       found.Line1,
		Line2:       found.Line2,
		City:        found.City,
		PostalCode:  found.PostalCode,
		CountryCode: found.CountryCode,
	}, nil
}
