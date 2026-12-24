package httpserver

import (
	"log/slog"
	"net/http"
	"runtime/debug"

	"github.com/go-chi/chi/v5/middleware"
)

// internalErrorMessage is all a client learns about an unexpected failure.
const internalErrorMessage = "something went wrong"

// WriteInternalError answers 500 without saying what went wrong. The caller logs
// that.
func WriteInternalError(w http.ResponseWriter) {
	WriteError(w, http.StatusInternalServerError, internalErrorMessage)
}

// recoverPanics answers a generic 500 for a handler that panics, and logs the
// panic in detail to logger.
func recoverPanics(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wrapped := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			defer func() {
				recovered := recover()
				if recovered == nil {
					return
				}
				// net/http's own way to abandon a response, which is no fault.
				if recovered == http.ErrAbortHandler {
					panic(recovered)
				}
				logger.ErrorContext(r.Context(), "request handler panicked",
					"method", r.Method, "path", r.URL.Path,
					"panic", recovered, "stack", string(debug.Stack()))
				// An answer already started cannot be replaced, so cut it off
				// rather than let it pass for complete.
				if wrapped.Status() != 0 {
					panic(http.ErrAbortHandler)
				}
				WriteInternalError(w)
			}()
			next.ServeHTTP(wrapped, r)
		})
	}
}
