// Package httpapi serves User over HTTP.
package httpapi

import (
	"crypto/ed25519"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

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
	router.Group(func(router chi.Router) {
		router.Use(auth.Require(h.verificationKey))
		router.Get("/profile", h.profile)
		router.Post("/addresses", h.addAddress)
		router.Get("/addresses", h.listAddresses)
		router.Get("/addresses/{id}", h.viewAddress)
		router.Put("/addresses/{id}", h.editAddress)
		router.Delete("/addresses/{id}", h.deleteAddress)
	})
}

// errorStatuses are the statuses of the errors a client is told about.
var errorStatuses = []struct {
	err    error
	status int
}{
	{profile.ErrNotFound, http.StatusNotFound},
	{profile.ErrAddressNotFound, http.StatusNotFound},
	{profile.ErrAddressLimit, http.StatusConflict},
}

// refuse answers for a use case that failed. Anything but a refusal the
// client is meant to see is unexpected, and logged under message.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, message string, err error) {
	if invalid, ok := errors.AsType[*profile.InvalidAddressError](err); ok {
		httpserver.WriteError(w, http.StatusBadRequest, invalid.Error())
		return
	}
	for _, known := range errorStatuses {
		if errors.Is(err, known.err) {
			// The known error's own text: what wraps it is not for the client.
			httpserver.WriteError(w, known.status, known.err.Error())
			return
		}
	}
	h.fail(w, r, message, err)
}

// caller returns the id of who is asking, for a handler that runs behind
// auth.Require. If it reports false, it has already answered.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request, message string) (uuid.UUID, bool) {
	id, ok := auth.UserID(r.Context())
	if !ok {
		h.fail(w, r, message, errors.New("no user id in the request context"))
	}
	return id, ok
}

// fail logs what went wrong and tells the client only that something did.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, message string, err error) {
	h.logger.ErrorContext(r.Context(), message, "error", err)
	httpserver.WriteInternalError(w)
}
