package httpapi

import (
	"net/http"
	"time"

	"github.com/sboy99/logigo/platform/httpserver"
)

type profileBody struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// profile answers with the caller's own profile. It runs behind auth.Require.
func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	const failed = "read profile failed"
	id, ok := h.caller(w, r, failed)
	if !ok {
		return
	}

	found, err := h.profiles.Find(r.Context(), id)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK,
		profileBody{UserID: found.UserID.String(), Email: found.Email, CreatedAt: found.CreatedAt.UTC()})
}
