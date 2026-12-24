package orders_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/servicetest"
)

func TestABookedDeliveryCanBeViewed(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)

	booked := s.book(t, ada, saved)

	want := order{
		ID:     booked.ID,
		Status: "pending",
		Pickup: address{Line1: "12 Park Street", Line2: "Flat 3", City: "Kolkata",
			PostalCode: "700016", CountryCode: "IN"},
		Dropoff:   address{Line1: "5 Camac Street", City: "Kolkata", PostalCode: "700017", CountryCode: "IN"},
		Amount:    5000,
		Currency:  "INR",
		CreatedAt: booked.CreatedAt,
	}
	if _, err := uuid.Parse(booked.ID); err != nil || booked != want {
		t.Fatalf("booked = %+v, want %+v with an id", booked, want)
	}
	if since := time.Since(booked.CreatedAt); since < -time.Minute || since > time.Minute {
		t.Errorf("created_at = %v, want about now", booked.CreatedAt)
	}
	viewed := readOrder(t, s.callAs(t, ada, http.MethodGet, "/orders/"+booked.ID, ""), http.StatusOK)
	if viewed != want {
		t.Errorf("viewed = %+v, want %+v", viewed, want)
	}
}

func TestABookingIsAnnouncedOnce(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	booked := s.book(t, ada, s.addresses.save(ada, home))

	published := s.created(t)

	if len(published) != 1 {
		t.Fatalf("published = %+v, want one order.created", published)
	}
	got := published[0]
	if got.Version != 1 || got.EventID == (uuid.UUID{}) || got.OccurredAt.IsZero() {
		t.Errorf("event = %+v, want version 1 with an event id and a time", got)
	}
	if got.OrderID.String() != booked.ID || got.CustomerID != ada || got.Amount != 5000 || got.Currency != "INR" {
		t.Errorf("event = %+v, want order %s of customer %s for 5000 INR", got, booked.ID, ada)
	}
}

func TestAnOrderIsSavedBeforeItIsAnnounced(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	authorization := "Bearer " + servicetest.Token(t, s.key, ada, time.Hour)
	statuses := make(chan int, 1)
	err := s.bus.Subscribe(events.OrderCreatedTopic, func(_ context.Context, payload []byte) error {
		var event events.OrderCreated
		if err := json.Unmarshal(payload, &event); err != nil {
			return err
		}
		status := servicetest.Call(t, http.MethodGet, s.url+"/orders/"+event.OrderID.String(), authorization, "").Status
		statuses <- status
		return nil
	})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}

	s.book(t, ada, s.addresses.save(ada, home))
	s.created(t)

	if got := <-statuses; got != http.StatusOK {
		t.Errorf("viewing the announced order answered %d, want 200", got)
	}
}

func TestTheOrderKeepsThePickupAddressItWasBookedWith(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	booked := s.book(t, ada, saved)

	moved := home
	moved.Line1 = "1 Main Road"
	for name, change := range map[string]func(){
		"edited":  func() { s.addresses.put(ada, saved, moved) },
		"deleted": func() { s.addresses.delete(ada, saved) },
	} {
		t.Run(name, func(t *testing.T) {
			change()

			viewed := readOrder(t, s.callAs(t, ada, http.MethodGet, "/orders/"+booked.ID, ""), http.StatusOK)

			if viewed != booked {
				t.Errorf("viewed = %+v, want it unchanged as %+v", viewed, booked)
			}
		})
	}
}

func TestACustomerSeesOnlyTheirOwnOrders(t *testing.T) {
	s := newService(t)
	ada, bob := uuid.NewV7(), uuid.NewV7()
	booked := s.book(t, ada, s.addresses.save(ada, home))

	// Another's id looks just like one that does not exist.
	for name, id := range map[string]string{
		"another's": booked.ID, "unknown": uuid.NewV7().String(), "not a UUID": "mine",
	} {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, bob, http.MethodGet, "/orders/"+id, "")

			wantRefusal(t, got, http.StatusNotFound, "order not found")
		})
	}
}

func TestABookingStandsWhenItCannotBeAnnounced(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	s.created(t) // closes the bus, so that it takes no more events

	booked := s.book(t, ada, saved)

	viewed := readOrder(t, s.callAs(t, ada, http.MethodGet, "/orders/"+booked.ID, ""), http.StatusOK)
	if viewed != booked {
		t.Errorf("viewed = %+v, want %+v", viewed, booked)
	}
	if logged := strings.Join(s.logs.ErrorLines(), ""); !strings.Contains(logged, "order.created not published") {
		t.Errorf("errors = %s, want the unpublished event reported", logged)
	}
}
