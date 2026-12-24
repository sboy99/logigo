// Package logging builds the structured loggers used by every service.
package logging

import (
	"io"
	"log/slog"
)

// New returns a logger that writes JSON to w and tags every record with the
// service name.
func New(w io.Writer, service string, level slog.Leveler) *slog.Logger {
	handler := slog.NewJSONHandler(w, &slog.HandlerOptions{Level: level})
	return slog.New(handler).With("service", service)
}
