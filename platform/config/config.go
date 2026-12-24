// Package config reads a program's settings from the environment.
package config

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"strconv"
)

const (
	listenAddrVar = "LISTEN_ADDR"
	logLevelVar   = "LOG_LEVEL"

	defaultListenAddr = ":8080"
	defaultLogLevel   = slog.LevelInfo
)

// Config holds the settings read once at startup.
type Config struct {
	ListenAddr string
	LogLevel   slog.Level
}

// Load reads the settings, using a default for each variable that is not set.
// A variable that is set to an invalid value, including an empty one, is an
// error naming it.
func Load() (Config, error) {
	listenAddr, err := loadListenAddr()
	if err != nil {
		return Config{}, fmt.Errorf("invalid %s: %w", listenAddrVar, err)
	}
	logLevel, err := loadLogLevel()
	if err != nil {
		return Config{}, fmt.Errorf("invalid %s: %w", logLevelVar, err)
	}
	return Config{ListenAddr: listenAddr, LogLevel: logLevel}, nil
}

func loadListenAddr() (string, error) {
	addr, ok := os.LookupEnv(listenAddrVar)
	if !ok {
		return defaultListenAddr, nil
	}
	_, port, err := net.SplitHostPort(addr)
	if err != nil {
		return "", err
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return "", fmt.Errorf("port %q is not a number from 0 to 65535", port)
	}
	return addr, nil
}

func loadLogLevel() (slog.Level, error) {
	text, ok := os.LookupEnv(logLevelVar)
	if !ok {
		return defaultLogLevel, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(text)); err != nil {
		return 0, err
	}
	return level, nil
}
