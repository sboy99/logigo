package httpapi

import (
	"errors"
	"net/http"
	"time"

	"github.com/sboy99/logigo/platform/auth"
	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

type profileBody struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// profile answers with the caller's own profile. It runs behind auth.Require.
func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	const failed = "read profile failed"
	id, ok := auth.UserID(r.Context())
	if !ok {
		h.fail(w, r, failed, errors.New("no user id in the request context"))
		return
	}

	found, err := h.profiles.Find(r.Context(), id)
	switch {
	case errors.Is(err, profile.ErrNotFound):
		// The known error's own text: what wraps it is not for the client.
		httpserver.WriteError(w, http.StatusNotFound, profile.ErrNotFound.Error())
		return
	case err != nil:
		h.fail(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK,
		profileBody{UserID: found.UserID.String(), Email: found.Email, CreatedAt: found.CreatedAt.UTC()})
}
