package orders_test

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/orders"
)

// errorLines returns the log's error lines.
func (s service) errorLines() []string {
	var lines []string
	for line := range strings.Lines(s.logs.String()) {
		if strings.Contains(line, `"level":"ERROR"`) {
			lines = append(lines, line)
		}
	}
	return lines
}

// wantNoOrder checks that no order was announced, which every saved one is. It
// closes the bus.
func (s service) wantNoOrder(t *testing.T) {
	t.Helper()

	if published := s.created(t); len(published) != 0 {
		t.Errorf("published = %+v, want no order", published)
	}
}

func TestAPickupAddressThatIsNotTheCustomersIsNotFound(t *testing.T) {
	s := newService(t)
	ada, bob := uuid.NewV7(), uuid.NewV7()
	adas := s.addresses.save(ada, home)

	for name, addressID := range map[string]uuid.UUID{"another's": adas, "unknown": uuid.NewV7()} {
		got := s.callAs(t, bob, http.MethodPost, "/orders", booking(addressID, dropoff))

		t.Run(name, func(t *testing.T) {
			wantRefusal(t, got, http.StatusNotFound, "pickup address not found")
		})
	}
	s.wantNoOrder(t)
}

// wantLookupFailure checks that a booking with the lookup answers 500, logs cause
// and creates no order.
func wantLookupFailure(t *testing.T, lookup lookupFunc, cause string) {
	t.Helper()

	s := serve(t, lookup)

	got := s.callAs(t, uuid.NewV7(), http.MethodPost, "/orders", booking(uuid.NewV7(), dropoff))

	wantRefusal(t, got, http.StatusInternalServerError, "something went wrong")
	if logged := strings.Join(s.errorLines(), ""); !strings.Contains(logged, cause) {
		t.Errorf("errors = %s, want %q", logged, cause)
	}
	s.wantNoOrder(t)
}

func TestAFailedAddressLookupCreatesNoOrder(t *testing.T) {
	wantLookupFailure(t, func(context.Context, uuid.UUID, uuid.UUID) (orders.Address, error) {
		return orders.Address{}, errors.New("user is down")
	}, "user is down")
}

func TestAStuckAddressLookupIsGivenUpOn(t *testing.T) {
	wantLookupFailure(t, func(ctx context.Context, _, _ uuid.UUID) (orders.Address, error) {
		select {
		case <-ctx.Done():
			return orders.Address{}, ctx.Err()
		case <-time.After(30 * time.Second):
			return home, nil
		}
	}, "context deadline exceeded")
}

func TestAnUnacceptableDropoffIsRefusedNamingTheField(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	long := func(length int) string { return strings.Repeat("a", length) }
	with := func(field, value string) string {
		fields := map[string]string{"line1": "5 Camac Street", "city": "Kolkata",
			"postal_code": "700017", "country_code": "IN"}
		fields[field] = value
		return marshal(t, fields)
	}

	tests := map[string]struct{ dropoff, message string }{
		"no first line":    {with("line1", "  "), "dropoff.line1 must not be empty"},
		"long first line":  {with("line1", long(201)), "dropoff.line1 must be at most 200 characters"},
		"long second line": {with("line2", long(201)), "dropoff.line2 must be at most 200 characters"},
		"no city":          {with("city", ""), "dropoff.city must not be empty"},
		"long city":        {with("city", long(101)), "dropoff.city must be at most 100 characters"},
		"no postal code":   {with("postal_code", ""), "dropoff.postal_code must not be empty"},
		"long postal code": {with("postal_code", long(21)), "dropoff.postal_code must be at most 20 characters"},
		"a null character": {with("city", "Kol\x00kata"), "dropoff.city must not contain control characters"},
		"no country code":  {with("country_code", ""), "dropoff.country_code must be two letters"},
		"three letters":    {with("country_code", "IND"), "dropoff.country_code must be two letters"},
		"not letters":      {with("country_code", "1N"), "dropoff.country_code must be two letters"},
		"a dotless i":      {with("country_code", "ın"), "dropoff.country_code must be two letters"},
		"no drop-off":      {`null`, "dropoff.line1 must not be empty"},
		"not an object":    {`"home"`, "dropoff must be an object"},
		"a number as city": {`{"city":5}`, "dropoff.city must be a string"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, ada, http.MethodPost, "/orders", booking(saved, test.dropoff))

			wantRefusal(t, got, http.StatusBadRequest, test.message)
		})
	}
	s.wantNoOrder(t)
}

func TestTheDropoffIsSavedTrimmed(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	to := `{"line1":" 5 Camac Street\n","line2":"  ","city":" Kolkata ",` +
		`"postal_code":" 700017 ","country_code":" in "}`

	got := s.callAs(t, ada, http.MethodPost, "/orders", booking(s.addresses.save(ada, home), to))

	want := address{Line1: "5 Camac Street", City: "Kolkata", PostalCode: "700017", CountryCode: "IN"}
	if booked := readOrder(t, got, http.StatusCreated); booked.Dropoff != want {
		t.Errorf("dropoff = %+v, want %+v", booked.Dropoff, want)
	}
}

func TestAnUnreadableBookingIsRefused(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	const notBooking = "body must be a JSON object with pickup_address_id and a dropoff address"
	const notID = "pickup_address_id must be an address's id"

	tests := map[string]struct{ body, message string }{
		"empty":                 {"", notBooking},
		"not JSON":              {"{", notBooking},
		"an array":              {"[]", notBooking},
		"no pickup address":     {`{"dropoff":` + dropoff + `}`, notID},
		"not an id":             {`{"pickup_address_id":"home","dropoff":` + dropoff + `}`, notID},
		"a number as pickup id": {`{"pickup_address_id":5}`, "pickup_address_id must be a string"},
		"too large":             {booking(saved, `{"line1":"`+strings.Repeat("a", 9000)+`"}`), "body is too large"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, ada, http.MethodPost, "/orders", test.body)

			wantRefusal(t, got, http.StatusBadRequest, test.message)
		})
	}
	s.wantNoOrder(t)
}

// requests are every request Orders answers.
var requests = map[string]struct{ method, path, body, failed string }{
	"book": {http.MethodPost, "/orders", booking(uuid.NewV7(), dropoff), "book delivery failed"},
	"view": {http.MethodGet, "/orders/01890000-0000-7000-8000-000000000000", "", "view order failed"},
}

func TestOrdersRefuseEveryTokenButAValidOne(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	authorizations := map[string]string{
		"no header":   "",
		"not a token": "Bearer not-a-token",
		"expired":     "Bearer " + servicetest.Token(t, s.key, ada, -time.Second),
		"wrong key":   "Bearer " + servicetest.Token(t, servicetest.NewKey(t), ada, time.Hour),
	}

	for action, request := range requests {
		for name, authorization := range authorizations {
			t.Run(action+" with "+name, func(t *testing.T) {
				got := s.call(t, request.method, request.path, authorization, request.body)

				wantRefusal(t, got, http.StatusUnauthorized, "missing or invalid token")
			})
		}
	}
}

func TestAnUnexpectedFailureIsGenericToTheClientAndLoggedInDetail(t *testing.T) {
	s := serve(t, lookupFunc(func(context.Context, uuid.UUID, uuid.UUID) (orders.Address, error) {
		return home, nil
	}))
	s.db.Close() // every query now fails

	for action, request := range requests {
		t.Run(action, func(t *testing.T) {
			got := s.callAs(t, uuid.NewV7(), request.method, request.path, request.body)

			wantRefusal(t, got, http.StatusInternalServerError, "something went wrong")
			logged := strings.Join(s.errorLines(), "")
			if !strings.Contains(logged, request.failed) || !strings.Contains(logged, "closed pool") {
				t.Errorf("errors = %s, want %q and its cause", logged, request.failed)
			}
		})
	}
	s.wantNoOrder(t)
}
