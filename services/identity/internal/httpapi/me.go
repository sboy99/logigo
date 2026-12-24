package httpapi

import (
	"errors"
	"net/http"

	"github.com/sboy99/logigo/platform/auth"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/identity/internal/account"
)

// me answers with the caller's own account. It runs behind auth.Require.
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	id, ok := auth.UserID(r.Context())
	if !ok {
		h.errors.Fail(w, r, "read account failed", errors.New("no user id in the request context"))
		return
	}

	found, err := h.accounts.Find(r.Context(), id)
	switch {
	case errors.Is(err, account.ErrNotFound):
		// The token is sound but names nobody here.
		auth.Refuse(w)
		return
	case err != nil:
		h.errors.Fail(w, r, "read account failed", err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, accountBody{ID: found.ID.String(), Email: found.Email})
}
