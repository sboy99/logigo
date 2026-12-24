// Package httpapi serves User over HTTP.
package httpapi

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sboy99/logigo/platform/auth"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// Handler answers User's requests.
type Handler struct {
	profiles        *profile.Service
	verificationKey ed25519.PublicKey
	logger          *slog.Logger
}

// NewHandler returns a Handler for profiles that accepts the tokens
// verificationKey verifies.
func NewHandler(profiles *profile.Service, verificationKey ed25519.PublicKey, logger *slog.Logger) *Handler {
	return &Handler{profiles: profiles, verificationKey: verificationKey, logger: logger}
}

// Routes adds User's routes to router. All of them need a token.
func (h *Handler) Routes(router chi.Router) {
	router.With(auth.Require(h.verificationKey)).Get("/profile", h.profile)
}

// fail logs what went wrong and tells the client only that something did.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, message string, err error) {
	h.logger.ErrorContext(r.Context(), message, "error", err)
	httpserver.WriteInternalError(w)
}
