package httpapi

import (
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/go-chi/chi/v5"

	"github.com/sboy99/logigo/platform/httpserver"
	"github.com/sboy99/logigo/services/orders/internal/order"
)

// maxBookingBodyBytes leaves room for the longest drop-off address, however its
// characters are escaped.
const maxBookingBodyBytes = 8 * 1024

// errNotBooking tells the client what a readable body holds. Its text is shown
// to them.
var errNotBooking = errors.New("body must be a JSON object with pickup_address_id and a dropoff address")

type addressBody struct {
	Line1       string `json:"line1"`
	Line2       string `json:"line2"`
	City        string `json:"city"`
	PostalCode  string `json:"postal_code"`
	CountryCode string `json:"country_code"`
}

type bookingBody struct {
	PickupAddressID string      `json:"pickup_address_id"`
	Dropoff         addressBody `json:"dropoff"`
}

type orderBody struct {
	ID        string      `json:"id"`
	Status    string      `json:"status"`
	Pickup    addressBody `json:"pickup"`
	Dropoff   addressBody `json:"dropoff"`
	Amount    int64       `json:"amount"`
	Currency  string      `json:"currency"`
	CreatedAt time.Time   `json:"created_at"`
}

func newOrderBody(booked order.Order) orderBody {
	return orderBody{
		ID:        booked.ID.String(),
		Status:    string(booked.Status),
		Pickup:    addressBody(booked.Pickup),
		Dropoff:   addressBody(booked.Dropoff),
		Amount:    booked.Amount,
		Currency:  booked.Currency,
		CreatedAt: booked.CreatedAt.UTC(),
	}
}

// readBooking reads a body holding exactly one JSON object. The text of its error
// is fit to show the client.
func readBooking(w http.ResponseWriter, r *http.Request) (order.Booking, error) {
	var body bookingBody
	err := httpserver.ReadJSON(w, r, maxBookingBodyBytes, &body)
	if wrong, ok := errors.AsType[*httpserver.FieldTypeError](err); ok {
		kind := "a string"
		if wrong.Field == "dropoff" {
			kind = "an object"
		}
		return order.Booking{}, errors.New(wrong.Field + " must be " + kind)
	}
	if errors.Is(err, httpserver.ErrMalformedBody) {
		return order.Booking{}, errNotBooking
	}
	if err != nil {
		return order.Booking{}, err
	}
	addressID, err := uuid.Parse(body.PickupAddressID)
	if err != nil {
		return order.Booking{}, errors.New("pickup_address_id must be an address's id")
	}
	return order.Booking{PickupAddressID: addressID, Dropoff: order.Address(body.Dropoff)}, nil
}

// book books a delivery for the caller. It runs behind auth.Require.
func (h *Handler) book(w http.ResponseWriter, r *http.Request) {
	const failed = "book delivery failed"
	customerID, ok := h.caller(w, r, failed)
	if !ok {
		return
	}
	key, err := readIdempotencyKey(r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	booking, err := readBooking(w, r)
	if err != nil {
		httpserver.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	booking.IdempotencyKey = key
	booked, isNew, err := h.orders.Book(r.Context(), customerID, booking)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	status := http.StatusOK
	if isNew {
		status = http.StatusCreated
	}
	httpserver.WriteData(w, status, newOrderBody(booked))
}

// view answers with one of the caller's orders. It runs behind auth.Require.
func (h *Handler) view(w http.ResponseWriter, r *http.Request) {
	const failed = "view order failed"
	customerID, ok := h.caller(w, r, failed)
	if !ok {
		return
	}
	orderID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		// No order has such an id.
		h.refuse(w, r, failed, order.ErrNotFound)
		return
	}

	found, err := h.orders.Find(r.Context(), customerID, orderID)
	if err != nil {
		h.refuse(w, r, failed, err)
		return
	}
	httpserver.WriteData(w, http.StatusOK, newOrderBody(found))
}
