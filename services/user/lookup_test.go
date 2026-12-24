package user_test

import (
	"errors"
	"net/http"
	"testing"
	"uuid"

	"github.com/sboy99/logigo/services/user"
)

func TestAnotherServiceCanLookUpASavedAddress(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)

	got, err := s.app.Address(t.Context(), ada, uuid.MustParse(saved.ID))

	want := user.Address{Line1: "12 Park Street", Line2: "Flat 3", City: "Kolkata",
		PostalCode: "700016", CountryCode: "IN"}
	if err != nil || got != want {
		t.Errorf("Address = %+v, %v, want %+v", got, err, want)
	}
}

func TestLookingUpAnAddressThatIsNotTheUsersReportsNotFound(t *testing.T) {
	s := newService(t)
	customers := s.newCustomers(t, 2)
	ada, bob := customers[0], customers[1]
	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	adas := uuid.MustParse(saved.ID)

	for name, asked := range map[string]struct{ userID, addressID uuid.UUID }{
		"another's":                  {bob, adas},
		"unknown":                    {ada, uuid.NewV7()},
		"a user with no profile yet": {uuid.NewV7(), adas},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := s.app.Address(t.Context(), asked.userID, asked.addressID)

			if !errors.Is(err, user.ErrAddressNotFound) || got != (user.Address{}) {
				t.Errorf("Address = %+v, %v, want ErrAddressNotFound", got, err)
			}
		})
	}
}

func TestAFailedLookupIsNotReportedAsNotFound(t *testing.T) {
	s := newService(t)
	s.db.Close() // every query now fails

	_, err := s.app.Address(t.Context(), uuid.NewV7(), uuid.NewV7())

	if err == nil || errors.Is(err, user.ErrAddressNotFound) {
		t.Errorf("Address returned %v, want another error", err)
	}
}
