// Package httpapi serves Identity over HTTP.
package httpapi

import (
	"crypto/ed25519"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sboy99/logigo/platform/auth"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// knownErrors are the account errors a client is told about.
var knownErrors = []httpserver.KnownError{
	{Err: account.ErrInvalidEmail, Status: http.StatusBadRequest},
	{Err: account.ErrInvalidPassword, Status: http.StatusBadRequest},
	{Err: account.ErrWrongCredentials, Status: http.StatusUnauthorized},
	{Err: account.ErrEmailTaken, Status: http.StatusConflict},
}

// Handler answers Identity's requests.
type Handler struct {
	accounts   *account.Service
	signingKey ed25519.PrivateKey
	errors     *httpserver.ErrorWriter
}

// NewHandler returns a Handler for accounts that signs tokens with signingKey.
func NewHandler(accounts *account.Service, signingKey ed25519.PrivateKey, logger *slog.Logger) *Handler {
	return &Handler{accounts: accounts, signingKey: signingKey,
		errors: httpserver.NewErrorWriter(logger, knownErrors...)}
}

// Routes adds Identity's routes to router.
func (h *Handler) Routes(router chi.Router) {
	router.Post("/register", h.register)
	router.Post("/login", h.login)
	public := h.signingKey.Public().(ed25519.PublicKey)
	router.With(auth.Require(public)).Get("/me", h.me)
}

type accountBody struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}
