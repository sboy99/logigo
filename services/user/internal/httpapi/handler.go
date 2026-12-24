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

// knownErrors are the profile errors a client is told about.
var knownErrors = []httpserver.KnownError{
	{Err: profile.ErrNotFound, Status: http.StatusNotFound},
	{Err: profile.ErrAddressNotFound, Status: http.StatusNotFound},
	{Err: profile.ErrAddressLimit, Status: http.StatusConflict},
}

// Handler answers User's requests.
type Handler struct {
	profiles        *profile.Service
	verificationKey ed25519.PublicKey
	errors          *httpserver.ErrorWriter
}

// NewHandler returns a Handler for profiles that accepts the tokens
// verificationKey verifies.
func NewHandler(profiles *profile.Service, verificationKey ed25519.PublicKey, logger *slog.Logger) *Handler {
	return &Handler{profiles: profiles, verificationKey: verificationKey,
		errors: httpserver.NewErrorWriter(logger, knownErrors...)}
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

// refuse answers for a use case that failed.
func (h *Handler) refuse(w http.ResponseWriter, r *http.Request, message string, err error) {
	// Its text names a field, so it is not one of the fixed knownErrors.
	if invalid, ok := errors.AsType[*profile.InvalidAddressError](err); ok {
		httpserver.WriteError(w, http.StatusBadRequest, invalid.Error())
		return
	}
	h.errors.Refuse(w, r, message, err)
}

// caller returns the id of who is asking, for a handler that runs behind
// auth.Require. If it reports false, it has already answered.
func (h *Handler) caller(w http.ResponseWriter, r *http.Request, message string) (uuid.UUID, bool) {
	id, ok := auth.UserID(r.Context())
	if !ok {
		h.errors.Fail(w, r, message, errors.New("no user id in the request context"))
	}
	return id, ok
}
