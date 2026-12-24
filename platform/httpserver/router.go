// Package httpserver builds and runs the HTTP server shared by every service.
package httpserver

import (
	"io"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// NewRouter returns a router with GET /healthz registered, which reports handler
// panics to logger. Callers add their own routes and middleware groups to it.
func NewRouter(logger *slog.Logger) *chi.Mux {
	router := chi.NewRouter()
	router.Use(recoverPanics(logger))
	router.Get("/healthz", healthz)
	router.NotFound(notFound)
	router.MethodNotAllowed(methodNotAllowed(router))
	return router
}

// healthz is a liveness check, so it depends on nothing but the process.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	// A failed write means the client has gone, so there is nobody to tell.
	_, _ = io.WriteString(w, `{"status":"ok"}`)
}

func notFound(w http.ResponseWriter, _ *http.Request) {
	WriteError(w, http.StatusNotFound, "not found")
}

// methodNotAllowed answers 405, naming in Allow the methods router has for the
// path. Chi leaves that header to a replacement handler.
func methodNotAllowed(router chi.Routes) http.HandlerFunc {
	methods := []string{
		http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodOptions,
	}
	return func(w http.ResponseWriter, r *http.Request) {
		for _, method := range methods {
			if router.Match(chi.NewRouteContext(), method, r.URL.EscapedPath()) {
				w.Header().Add("Allow", method)
			}
		}
		WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
