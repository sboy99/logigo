// Command all runs every service in one process.
package main

import (
	"context"
	"crypto/ed25519"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/logging"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/services/identity"
	"github.com/sboy99/logigo/services/orders"
	"github.com/sboy99/logigo/services/user"
)

const (
	serviceName  = "all"
	identityName = "identity"
	userName     = "user"
	ordersName   = "orders"

	// startupTimeout bounds reaching the databases and migrating them.
	startupTimeout = 30 * time.Second
)

func main() {
	cfg, err := loadSettings()
	if err != nil {
		// The configured level is unknown here, so report at the default one.
		logging.New(os.Stdout, serviceName, slog.LevelInfo).Error("startup failed", "error", err)
		os.Exit(1)
	}

	logger := logging.New(os.Stdout, serviceName, cfg.LogLevel)
	if err := run(cfg, logger); err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(cfg settings, logger *slog.Logger) error {
	// net/http reports handler panics and accept errors through the standard
	// log package, so send that through the same JSON handler.
	log.SetFlags(0)
	log.SetOutput(slog.NewLogLogger(logger.Handler(), slog.LevelError).Writer())

	logger.Info("starting")

	// Watch for signals before listening, so that none arriving once the
	// server is reachable is missed.
	ctx := cancelOnSignal(logger, cfg.ShutdownTimeout)

	identityDB, err := pgxpool.New(ctx, cfg.identityDatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", identityDatabaseURLVar, err)
	}
	defer identityDB.Close()
	userDB, err := pgxpool.New(ctx, cfg.userDatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", userDatabaseURLVar, err)
	}
	defer userDB.Close()

	ordersDB, err := pgxpool.New(ctx, cfg.ordersDatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", ordersDatabaseURLVar, err)
	}
	defer ordersDB.Close()

	bus := membus.New(logger, membus.DuplicateEvery(cfg.duplicateEvery))
	router := httpserver.NewRouter(logger)
	if err := addIdentity(ctx, router, cfg, identityDB, bus); err != nil {
		return fmt.Errorf("start %s: %w", identityName, err)
	}
	// User subscribes here, before the server listens, so it misses no
	// registration.
	users, err := addUser(ctx, router, cfg, userDB, bus)
	if err != nil {
		return fmt.Errorf("start %s: %w", userName, err)
	}
	// Orders subscribes here, likewise before the server listens.
	if err := addOrders(ctx, router, cfg, ordersDB, bus, userAddresses{users: users}); err != nil {
		return fmt.Errorf("start %s: %w", ordersName, err)
	}

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("listening", "address", listener.Addr().String())

	// The bus drains once the server has stopped, so no request can add to what
	// is pending, and within the same timeout.
	if err := httpserver.Run(ctx, listener, router, cfg.ShutdownTimeout, bus.Close); err != nil {
		return err
	}
	logger.Info("shutdown complete")
	return nil
}

// addIdentity starts the Identity service and adds its routes to router.
func addIdentity(ctx context.Context, router chi.Router, cfg settings,
	db *pgxpool.Pool, publisher messaging.Publisher) error {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	app, err := identity.New(ctx, identity.Deps{
		DB:         db,
		Publisher:  publisher,
		Logger:     logging.New(os.Stdout, identityName, cfg.LogLevel),
		SigningKey: cfg.identitySigningKey,
	})
	if err != nil {
		return err
	}
	app.Routes(router)
	return nil
}

// addUser starts the User service, adds its routes to router and returns it.
func addUser(ctx context.Context, router chi.Router, cfg settings,
	db *pgxpool.Pool, subscriber messaging.Subscriber) (*user.App, error) {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	app, err := user.New(ctx, user.Deps{
		DB:         db,
		Subscriber: subscriber,
		Logger:     logging.New(os.Stdout, userName, cfg.LogLevel),
		// User verifies tokens and must never be able to sign them.
		VerificationKey: cfg.identitySigningKey.Public().(ed25519.PublicKey),
	})
	if err != nil {
		return nil, err
	}
	app.Routes(router)
	return app, nil
}

// addOrders starts the Orders service and adds its routes to router.
func addOrders(ctx context.Context, router chi.Router, cfg settings,
	db *pgxpool.Pool, bus *membus.Bus, addresses orders.AddressLookup) error {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	app, err := orders.New(ctx, orders.Deps{
		DB:         db,
		Publisher:  bus,
		Subscriber: bus,
		Addresses:  addresses,
		Logger:     logging.New(os.Stdout, ordersName, cfg.LogLevel),
		// Orders, like User, only verifies tokens.
		VerificationKey: cfg.identitySigningKey.Public().(ed25519.PublicKey),
	})
	if err != nil {
		return err
	}
	app.Routes(router)
	return nil
}

// cancelOnSignal returns a context that is cancelled by the first SIGINT or
// SIGTERM. Default signal handling is restored at that point, so a second signal
// kills the program.
func cancelOnSignal(logger *slog.Logger, shutdownTimeout time.Duration) context.Context {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, os.Interrupt, syscall.SIGTERM)

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		received := <-signals
		signal.Stop(signals)
		logger.Info("shutdown started",
			"signal", received.String(), "timeout", shutdownTimeout.String())
		cancel()
	}()
	return ctx
}
