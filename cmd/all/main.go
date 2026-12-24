// Command all runs every service in one process.
package main

import (
	"context"
	"fmt"
	"log"
	"log/slog"
	"net"
	"os"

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

	listener, err := net.Listen("tcp", cfg.ListenAddr)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	logger.Info("listening", "address", listener.Addr().String())

	// Nothing cancels this context and there is nothing to drain yet, so the
	// program runs until it is killed.
	return httpserver.Run(context.Background(), listener, httpserver.NewRouter(), 0)
}
