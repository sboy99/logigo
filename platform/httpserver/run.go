package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"
)

// WriteTimeout bounds how long a request has to be answered, during shutdown
// too.
const WriteTimeout = 30 * time.Second

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 15 * time.Second
	idleTimeout       = 60 * time.Second
)

// Run serves handler on listener and blocks until ctx is cancelled or serving
// fails. It takes ownership of listener and closes it.
//
// Cancelling ctx starts a graceful shutdown: new connections are refused and
// Run returns nil once the open requests have finished. Requests still open
// after shutdownTimeout have their connections closed and Run returns an error.
// WriteTimeout still applies to each request, so a shutdownTimeout longer than
// it gives a response no more time; config.Load rejects such a value.
func Run(ctx context.Context, listener net.Listener, handler http.Handler, shutdownTimeout time.Duration) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       idleTimeout,
	}

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// ctx is already cancelled, so the drain needs a deadline of its own.
	drainCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(drainCtx); err != nil {
		// Some requests outlasted the timeout, so cut their connections.
		return fmt.Errorf("shutdown: %w", errors.Join(err, server.Close()))
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
