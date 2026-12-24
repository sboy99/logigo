package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// tokenLifetime is how long a login lasts.
const tokenLifetime = time.Hour

type tokenBody struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	body, err := readCredentials(w, r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	found, err := h.accounts.Login(r.Context(), body.Email, body.Password)
	switch {
	case errors.Is(err, account.ErrInvalidEmail), errors.Is(err, account.ErrInvalidPassword):
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	case errors.Is(err, account.ErrWrongCredentials):
		httpserver.WriteError(w, http.StatusUnauthorized, account.ErrWrongCredentials.Error())
		return
	case err != nil:
		h.fail(w, r, "login failed", err)
		return
	}

	// A token holds whole seconds, so the expiry reported is cut to match.
	now := time.Now().UTC().Truncate(time.Second)
	expiresAt := now.Add(tokenLifetime)
	token, err := jwt.NewWithClaims(jwt.SigningMethodEdDSA, jwt.RegisteredClaims{
		Subject:   found.ID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}).SignedString(h.signingKey)
	if err != nil {
		h.fail(w, r, "sign token failed", err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, tokenBody{Token: token, ExpiresAt: expiresAt})
}
