// Package identity is the service that owns accounts.
package identity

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
	"github.com/sboy99/logigo/services/identity/internal/account"
	"github.com/sboy99/logigo/services/identity/internal/httpapi"
	"github.com/sboy99/logigo/services/identity/internal/postgres"
	"github.com/sboy99/logigo/services/identity/internal/producer"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Deps is what Identity needs from the program that runs it.
type Deps struct {
	// DB is a pool on Identity's own database. The caller closes it.
	DB *pgxpool.Pool
	// Publisher receives Identity's events.
	Publisher messaging.Publisher
	Logger    *slog.Logger
	// SigningKey signs login tokens. Its public key verifies them.
	SigningKey ed25519.PrivateKey
}

// App is a running Identity service.
type App struct {
	handler *httpapi.Handler
}

// New applies Identity's migrations to the database and returns the service.
// ctx bounds that startup work only.
func New(ctx context.Context, deps Deps) (*App, error) {
	if err := deps.DB.Ping(ctx); err != nil {
		return nil, fmt.Errorf("connect to the identity database: %w", err)
	}
	// Signing panics on a key of any other length.
	if len(deps.SigningKey) != ed25519.PrivateKeySize {
		return nil, errors.New("the signing key is not an Ed25519 private key")
	}
	if err := migrate.Up(ctx, deps.DB, migrations, deps.Logger); err != nil {
		return nil, fmt.Errorf("migrate the identity database: %w", err)
	}
	accountProducer := producer.New(deps.Publisher, deps.Logger)
	accounts := account.NewService(postgres.NewRepository(deps.DB), accountProducer)
	return &App{handler: httpapi.NewHandler(accounts, deps.SigningKey, deps.Logger)}, nil
}

// Routes adds Identity's HTTP routes to router.
func (a *App) Routes(router chi.Router) {
	a.handler.Routes(router)
}
