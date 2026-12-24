// Package httpserver builds and runs the HTTP server shared by every service.
package httpserver

import (
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
)

// NewRouter returns a router with GET /healthz registered. Callers add their
// own routes and middleware groups to it.
func NewRouter() *chi.Mux {
	router := chi.NewRouter()
	router.Get("/healthz", healthz)
	return router
}

// healthz is a liveness check, so it depends on nothing but the process.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	// A failed write means the client has gone, so there is nobody to tell.
	_, _ = io.WriteString(w, `{"status":"ok"}`)
}
