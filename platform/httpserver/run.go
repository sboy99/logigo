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

// Drain finishes work that requests left behind, giving up when ctx is done.
type Drain func(ctx context.Context) error

// Run serves handler on listener and blocks until ctx is cancelled or serving
// fails. It takes ownership of listener and closes it.
//
// Cancelling ctx starts a graceful shutdown: new connections are refused, the
// open requests are finished and then each of drains runs. They all share
// shutdownTimeout. Requests still open when it runs out have their connections
// closed, and the drains are given a context that is already done. WriteTimeout
// still applies to each request, so a shutdownTimeout longer than it gives a
// response no more time; config.Load rejects such a value.
//
// The drains also run, with a timeout of shutdownTimeout, if serving fails.
func Run(ctx context.Context, listener net.Listener, handler http.Handler,
	shutdownTimeout time.Duration, drains ...Drain) error {
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		WriteTimeout:      WriteTimeout,
		IdleTimeout:       idleTimeout,
	}

	served := make(chan error, 1)
	go func() { served <- server.Serve(listener) }()

	var failed error
	select {
	case err := <-served:
		failed = fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	// ctx may be cancelled already, so the shutdown needs a deadline of its own.
	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
	defer cancel()
	if failed == nil {
		failed = stop(shutdownCtx, server, served)
	}
	errs := []error{failed}
	for _, drain := range drains {
		errs = append(errs, drain(shutdownCtx))
	}
	return errors.Join(errs...)
}

// stop shuts server down, letting the open requests finish until ctx is done.
func stop(ctx context.Context, server *http.Server, served <-chan error) error {
	if err := server.Shutdown(ctx); err != nil {
		// Some requests outlasted the timeout, so cut their connections.
		return fmt.Errorf("shutdown: %w", errors.Join(err, server.Close()))
	}
	if err := <-served; !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}
	return nil
}
