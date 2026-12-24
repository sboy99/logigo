// Command all runs every service in one process.
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/sboy99/logigo/platform/config"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/platform/logging"
)

const serviceName = "all"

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

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("listening", "address", listener.Addr().String())

	if err := httpserver.Run(ctx, listener, httpserver.NewRouter(), cfg.ShutdownTimeout); err != nil {
		return err
	}
	logger.Info("shutdown complete")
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
