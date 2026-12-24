// Package config reads a program's settings from the environment.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
	"time"

	"github.com/sboy99/logigo/platform/httpserver"
)

const (
	listenAddrVar = "LISTEN_ADDR"
	logLevelVar   = "LOG_LEVEL"

	shutdownTimeoutVar = "SHUTDOWN_TIMEOUT"

	defaultListenAddr      = ":8080"
	defaultLogLevel        = slog.LevelInfo
	defaultShutdownTimeout = 10 * time.Second
)

// Config holds the settings every program reads once at startup. A program reads
// its services' settings itself, with Require and Optional.
type Config struct {
	ListenAddr      string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration
}

// Load reads the settings, using a default for each variable that is not set. A
// variable set to an invalid value, including an empty one, is an error naming
// it.
func Load() (Config, error) {
	listenAddr, err := Optional(listenAddrVar, defaultListenAddr, parseListenAddr)
	if err != nil {
		return Config{}, err
	}
	logLevel, err := Optional(logLevelVar, defaultLogLevel, parseLogLevel)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := Optional(shutdownTimeoutVar, defaultShutdownTimeout, parseShutdownTimeout)
	if err != nil {
		return Config{}, err
	}
	return Config{
		ListenAddr:      listenAddr,
		LogLevel:        logLevel,
		ShutdownTimeout: shutdownTimeout,
	}, nil
}

// Require parses the variable called name, which has no default: not being set,
// or being empty, is an error naming it. So is a value parse refuses. The error
// quotes parse's, so parse must not quote a secret.
func Require[T any](name string, parse func(string) (T, error)) (T, error) {
	var zero T
	text := os.Getenv(name)
	if text == "" {
		return zero, fmt.Errorf("%s is required, see .env.example", name)
	}
	value, err := parse(text)
	if err != nil {
		return zero, fmt.Errorf("invalid %s: %w", name, err)
	}
	return value, nil
}

// Optional parses the variable called name, or returns fallback if it is not set.
// A value parse refuses, including an empty one, is an error naming it that
// quotes parse's.
func Optional[T any](name string, fallback T, parse func(string) (T, error)) (T, error) {
	text, ok := os.LookupEnv(name)
	if !ok {
		return fallback, nil
	}
	value, err := parse(text)
	if err != nil {
		var zero T
		return zero, fmt.Errorf("invalid %s: %w", name, err)
	}
	return value, nil
}

func parseListenAddr(addr string) (string, error) {
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return "", fmt.Errorf("port %q is not a number from 0 to 65535", port)
	}
	return addr, nil
}

func parseLogLevel(text string) (slog.Level, error) {
	var level slog.Level
	if err := level.UnmarshalText([]byte(text)); err != nil {
		return 0, err
	}
	return level, nil
}

func parseShutdownTimeout(text string) (time.Duration, error) {
	timeout, err := time.ParseDuration(text)
	if err != nil {
		return 0, err
	}
	if timeout <= 0 {
		return 0, fmt.Errorf("%q is not a positive duration", text)
	}
	if timeout > httpserver.WriteTimeout {
		return 0, fmt.Errorf("%q is longer than the server's write timeout of %s", text, httpserver.WriteTimeout)
	}
	return timeout, nil
}
