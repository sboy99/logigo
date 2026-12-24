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

	// IdentityDatabaseURLVar holds a secret, so it has no default.
	IdentityDatabaseURLVar = "IDENTITY_DATABASE_URL"

	defaultListenAddr      = ":8080"
	defaultLogLevel        = slog.LevelInfo
	defaultShutdownTimeout = 10 * time.Second
)

// Config holds the settings read once at startup.
type Config struct {
	ListenAddr      string
	LogLevel        slog.Level
	ShutdownTimeout time.Duration

	IdentityDatabaseURL string
}

// Load reads the settings, using a default for each optional variable that is
// not set. A required variable that is missing, and any variable set to an
// invalid value, including an empty one, is an error naming it.
func Load() (Config, error) {
	listenAddr, err := load(listenAddrVar, defaultListenAddr, parseListenAddr)
	if err != nil {
		return Config{}, err
	}
	logLevel, err := load(logLevelVar, defaultLogLevel, parseLogLevel)
	if err != nil {
		return Config{}, err
	}
	shutdownTimeout, err := load(shutdownTimeoutVar, defaultShutdownTimeout, parseShutdownTimeout)
	if err != nil {
		return Config{}, err
	}
	identityDatabaseURL, err := require(IdentityDatabaseURLVar)
	if err != nil {
		return Config{}, err
	}
	return Config{
		ListenAddr:      listenAddr,
		LogLevel:        logLevel,
		ShutdownTimeout: shutdownTimeout,

		IdentityDatabaseURL: identityDatabaseURL,
	}, nil
}

// require returns the variable called name, which must be set and not empty.
func require(name string) (string, error) {
	value := os.Getenv(name)
	if value == "" {
		return "", fmt.Errorf("%s is required, see .env.example", name)
	}
	return value, nil
}

// load parses the variable called name, or returns fallback if it is not set.
func load[T any](name string, fallback T, parse func(string) (T, error)) (T, error) {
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
