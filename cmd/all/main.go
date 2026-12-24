// Command all runs every service in one process.
package main

import (
	"context"
	"errors"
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

	"github.com/sboy99/logigo/platform/config"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/logging"
	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/services/identity"
)

const (
	serviceName  = "all"
	identityName = "identity"

	// startupTimeout bounds reaching the databases and migrating them.
	startupTimeout = 30 * time.Second
)

func main() {
	cfg, err := config.Load()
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

func run(cfg config.Config, logger *slog.Logger) error {
	// net/http reports handler panics and accept errors through the standard
	// log package, so send that through the same JSON handler.
	log.SetFlags(0)
	log.SetOutput(slog.NewLogLogger(logger.Handler(), slog.LevelError).Writer())

	logger.Info("starting")

	// Watch for signals before listening, so that none arriving once the
	// server is reachable is missed.
	ctx := cancelOnSignal(logger, cfg.ShutdownTimeout)

	identityDB, err := pgxpool.New(ctx, cfg.IdentityDatabaseURL)
	if err != nil {
		return fmt.Errorf("invalid %s: %w", config.IdentityDatabaseURLVar, err)
	}
	defer identityDB.Close()

	bus := membus.New(logger)
	router := httpserver.NewRouter(logger)
	if err := addIdentity(ctx, router, cfg, identityDB, bus); err != nil {
		return fmt.Errorf("start %s: %w", identityName, err)
	}

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("listening", "address", listener.Addr().String())

	// The server has stopped by the time the bus drains, so no request can add
	// to what is pending. Drain even if the server failed.
	serveErr := httpserver.Run(ctx, listener, router, cfg.ShutdownTimeout)
	if err := errors.Join(serveErr, drain(bus, cfg.ShutdownTimeout)); err != nil {
		return err
	}
	logger.Info("shutdown complete")
	return nil
}

// drain waits for the pending event deliveries, for at most timeout.
func drain(bus *membus.Bus, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return bus.Close(ctx)
}

// addIdentity starts the Identity service and adds its routes to router.
func addIdentity(ctx context.Context, router chi.Router, cfg config.Config,
	db *pgxpool.Pool, publisher messaging.Publisher) error {
	ctx, cancel := context.WithTimeout(ctx, startupTimeout)
	defer cancel()

	app, err := identity.New(ctx, identity.Deps{
		DB:         db,
		Publisher:  publisher,
		Logger:     logging.New(os.Stdout, identityName, cfg.LogLevel),
		SigningKey: cfg.IdentitySigningKey,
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
