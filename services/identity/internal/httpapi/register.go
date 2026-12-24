package httpapi

import (
	"net/http"

	"github.com/sboy99/logigo/platform/httpserver"
)

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	credentials, err := readCredentials(w, r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	created, err := h.accounts.Register(r.Context(), credentials)
	if err != nil {
		h.errors.Refuse(w, r, "register failed", err)
		return
	}
	httpserver.WriteData(w, http.StatusCreated, accountBody{ID: created.ID.String(), Email: created.Email})
}
