// Package httpapi serves Identity over HTTP.
package httpapi

import (
	"crypto/ed25519"
	"errors"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/sboy99/logigo/platform/auth"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// Handler answers Identity's requests.
type Handler struct {
	accounts   *account.Service
	signingKey ed25519.PrivateKey
	logger     *slog.Logger
}

// NewHandler returns a Handler for accounts that signs tokens with signingKey.
func NewHandler(accounts *account.Service, signingKey ed25519.PrivateKey, logger *slog.Logger) *Handler {
	return &Handler{accounts: accounts, signingKey: signingKey, logger: logger}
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

// errorStatuses are the statuses of the errors a client is told about.
var errorStatuses = []struct {
	err    error
	status int
}{
	{account.ErrInvalidEmail, http.StatusBadRequest},
	{account.ErrInvalidPassword, http.StatusBadRequest},
	{account.ErrWrongCredentials, http.StatusUnauthorized},
	{account.ErrEmailTaken, http.StatusConflict},
}

// refuse answers for an account use case that failed. Any error not in
// errorStatuses is unexpected, and logged under message.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, message string, err error) {
	for _, known := range errorStatuses {
		if errors.Is(err, known.err) {
			// The known error's own text: what wraps it is not for the client.
			httpserver.WriteError(w, known.status, known.err.Error())
			return
		}
	}
	h.fail(w, r, message, err)
}

// fail logs what went wrong and tells the client only that something did.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, message string, err error) {
	h.logger.ErrorContext(r.Context(), message, "error", err)
	httpserver.WriteInternalError(w)
}
