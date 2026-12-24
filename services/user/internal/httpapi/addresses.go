package httpapi

import (
	"errors"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/user/internal/profile"
)

// maxAddressBodyBytes leaves room for the longest address, however its
// characters are escaped.
const maxAddressBodyBytes = 8 * 1024

// errNotAddress tells the client what a readable body holds. Its text is shown
// to them.
var errNotAddress = errors.New("body must be a JSON object with an address's fields as strings")

type addressFieldsBody struct {
	Label       string `json:"label"`
	Line1       string `json:"line1"`
	Line2       string `json:"line2"`
	City        string `json:"city"`
	PostalCode  string `json:"postal_code"`
	CountryCode string `json:"country_code"`
}

type addressBody struct {
	ID string `json:"id"`
	addressFieldsBody
}

func newAddressBody(address profile.Address) addressBody {
	return addressBody{ID: address.ID.String(), addressFieldsBody: addressFieldsBody(address.AddressFields)}
}

// readAddress reads a body holding exactly one JSON object. The text of its
// error is fit to show the client.
func readAddress(w http.ResponseWriter, r *http.Request) (profile.AddressFields, error) {
	var body addressFieldsBody
	err := httpserver.ReadJSON(w, r, maxAddressBodyBytes, &body)
	if wrong, ok := errors.AsType[*httpserver.FieldTypeError](err); ok {
		return profile.AddressFields{}, &profile.InvalidAddressError{
			Field:   wrong.Field,
			Problem: "must be a string",
		}
	}
	if errors.Is(err, httpserver.ErrMalformedBody) {
		return profile.AddressFields{}, errNotAddress
	}
	if err != nil {
		return profile.AddressFields{}, err
	}
	return profile.AddressFields(body), nil
}

// addAddress saves an address for the caller. It runs behind auth.Require.
func (h *Handler) addAddress(w http.ResponseWriter, r *http.Request) {
	const failed = "add address failed"
	userID, ok := h.caller(w, r, failed)
	if !ok {
		return
	}
	fields, err := readAddress(w, r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	added, err := h.profiles.AddAddress(r.Context(), userID, fields)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusCreated, newAddressBody(added))
}

// listAddresses answers with the caller's addresses. It runs behind auth.Require.
func (h *Handler) listAddresses(w http.ResponseWriter, r *http.Request) {
	const failed = "list addresses failed"
	userID, ok := h.caller(w, r, failed)
	if !ok {
		return
	}

	addresses, err := h.profiles.Addresses(r.Context(), userID)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	// Made empty rather than nil, which would encode as null.
	bodies := make([]addressBody, 0, len(addresses))
	for _, address := range addresses {
		bodies = append(bodies, newAddressBody(address))
	}
	httpserver.WriteData(w, http.StatusOK, bodies)
}

// viewAddress answers with one of the caller's addresses. It runs behind
// auth.Require.
func (h *Handler) viewAddress(w http.ResponseWriter, r *http.Request) {
	const failed = "view address failed"
	userID, addressID, ok := h.callerAndAddressID(w, r, failed)
	if !ok {
		return
	}

	found, err := h.profiles.Address(r.Context(), userID, addressID)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, newAddressBody(found))
}

// editAddress replaces one of the caller's addresses. It runs behind
// auth.Require.
func (h *Handler) editAddress(w http.ResponseWriter, r *http.Request) {
	const failed = "edit address failed"
	userID, addressID, ok := h.callerAndAddressID(w, r, failed)
	if !ok {
		return
	}
	fields, err := readAddress(w, r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	edited, err := h.profiles.EditAddress(r.Context(), userID, addressID, fields)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, newAddressBody(edited))
}

// deleteAddress removes one of the caller's addresses. It runs behind
// auth.Require.
func (h *Handler) deleteAddress(w http.ResponseWriter, r *http.Request) {
	const failed = "delete address failed"
	userID, addressID, ok := h.callerAndAddressID(w, r, failed)
	if !ok {
		return
	}

	if err := h.profiles.DeleteAddress(r.Context(), userID, addressID); err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, nil)
}

// callerAndAddressID returns who is asking and the address id in the path. If it
// reports false, it has already answered.
func (h *Handler) callerAndAddressID(w http.ResponseWriter, r *http.Request,
	message string) (userID, addressID uuid.UUID, ok bool) {
	userID, ok = h.caller(w, r, message)
	if !ok {
		return uuid.UUID{}, uuid.UUID{}, false
	}
	addressID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// No address has such an id.
		h.refuse(w, r, message, profile.ErrAddressNotFound)
		return uuid.UUID{}, uuid.UUID{}, false
	}
	return userID, addressID, true
}
