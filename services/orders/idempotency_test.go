package orders_test

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"uuid"

	"github.com/sboy99/logigo/services/orders"
)

// bookWithKey sends a booking under key.
func (s service) bookWithKey(t *testing.T, userID uuid.UUID, key, body string) response {
	t.Helper()

	return s.callAs(t, userID, http.MethodPost, "/orders", body, keyed(key))
}

func TestABookingNeedsAUsableKey(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	body := booking(s.addresses.save(ada, home), dropoff)

	const missing = "Idempotency-Key header is required"
	tests := map[string]struct {
		headers http.Header
		message string
	}{
		"no header":   {http.Header{"Accept": {"application/json"}}, missing},
		"empty":       {keyed(""), missing},
		"only spaces": {keyed("   "), missing},
		"too long":    {keyed(strings.Repeat("k", 256)), "Idempotency-Key must be at most 255 characters"},
		"not ASCII":   {keyed("k\xff"), "Idempotency-Key must be printable ASCII"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, ada, http.MethodPost, "/orders", body, test.headers)

			wantRefusal(t, got, http.StatusBadRequest, test.message)
		})
	}
	s.wantNoOrder(t)
}

func TestTheLongestKeyIsAccepted(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()

	got := s.bookWithKey(t, ada, strings.Repeat("k", 255), booking(s.addresses.save(ada, home), dropoff))

	readOrder(t, got, http.StatusCreated)
}

// countingLookup answers from an address book and counts how often it is asked.
type countingLookup struct {
	*addressBook
	asked atomic.Int32
}

func (c *countingLookup) Address(ctx context.Context, userID, addressID uuid.UUID) (orders.Address, error) {
	c.asked.Add(1)
	return c.addressBook.Address(ctx, userID, addressID)
}

func TestARepeatedBookingAnswersTheFirstOrder(t *testing.T) {
	book := &addressBook{saved: map[[2]uuid.UUID]orders.Address{}}
	lookup := &countingLookup{addressBook: book}
	s := serve(t, lookup)
	ada := uuid.NewV7()
	saved := book.save(ada, home)
	first := readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusCreated)

	again := readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusOK)

	if again != first {
		t.Errorf("repeat = %+v, want the first order %+v", again, first)
	}
	if asked := lookup.asked.Load(); asked != 1 {
		t.Errorf("the address was looked up %d times, want once", asked)
	}
	if published := s.created(t); len(published) != 1 {
		t.Errorf("published = %+v, want one order.created", published)
	}
}

func TestARepeatAnswersTheOrderAsItIsNow(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	first := readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusCreated)
	s.succeed(t, paymentSucceeded(first.ID))
	s.close(t)

	got := s.bookWithKey(t, ada, "tap", booking(saved, dropoff))

	want := first
	want.Status = "paid"
	if again := readOrder(t, got, http.StatusOK); again != want {
		t.Errorf("repeat = %+v, want %+v", again, want)
	}
}

// A request is the same when it books the same delivery, however it is written.
func TestARepeatMayBeWrittenDifferently(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	first := readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusCreated)
	rewritten := `{"country_code":" in ","postal_code":"700017","city":"Kolkata ","line2":"","line1":"5 Camac Street"}`

	got := s.bookWithKey(t, ada, "tap", booking(saved, rewritten))

	if again := readOrder(t, got, http.StatusOK); again != first {
		t.Errorf("repeat = %+v, want the first order %+v", again, first)
	}
}

func TestARepeatWorksAfterThePickupAddressIsDeleted(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved := s.addresses.save(ada, home)
	first := readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusCreated)
	s.addresses.delete(ada, saved)

	got := s.bookWithKey(t, ada, "tap", booking(saved, dropoff))

	if again := readOrder(t, got, http.StatusOK); again != first {
		t.Errorf("repeat = %+v, want the first order %+v", again, first)
	}
}

func TestAKeyCannotBeReusedForADifferentRequest(t *testing.T) {
	s := newService(t)
	ada := uuid.NewV7()
	saved, other := s.addresses.save(ada, home), s.addresses.save(ada, home)
	readOrder(t, s.bookWithKey(t, ada, "tap", booking(saved, dropoff)), http.StatusCreated)

	for name, body := range map[string]string{
		"another pickup address": booking(other, dropoff),
		"another drop-off":       booking(saved, strings.Replace(dropoff, "5 Camac", "6 Camac", 1)),
		"an extra line":          booking(saved, strings.Replace(dropoff, "{", `{"line2":"Flat 1",`, 1)),
	} {
		t.Run(name, func(t *testing.T) {
			got := s.bookWithKey(t, ada, "tap", body)

			wantRefusal(t, got, http.StatusUnprocessableEntity,
				"Idempotency-Key was already used for a different booking")
		})
	}
	if published := s.created(t); len(published) != 1 {
		t.Errorf("published = %+v, want one order.created", published)
	}
}

func TestKeysBelongToTheCustomer(t *testing.T) {
	s := newService(t)
	ada, bob := uuid.NewV7(), uuid.NewV7()
	adas, bobs := s.addresses.save(ada, home), s.addresses.save(bob, home)
	first := readOrder(t, s.bookWithKey(t, ada, "tap", booking(adas, dropoff)), http.StatusCreated)

	anothers := readOrder(t, s.bookWithKey(t, bob, "tap", booking(bobs, dropoff)), http.StatusCreated)
	anotherKey := readOrder(t, s.bookWithKey(t, ada, "tap again", booking(adas, dropoff)), http.StatusCreated)

	if anothers.ID == first.ID || anotherKey.ID == first.ID {
		t.Errorf("orders = %s, %s, %s, want three", first.ID, anothers.ID, anotherKey.ID)
	}
	if published := s.created(t); len(published) != 3 {
		t.Errorf("published = %+v, want three order.created", published)
	}
}

func TestAFailedBookingLeavesTheKeyUnused(t *testing.T) {
	s := newService(t)
	ada, later := uuid.NewV7(), uuid.NewV7()
	wantRefusal(t, s.bookWithKey(t, ada, "tap", booking(later, `null`)),
		http.StatusBadRequest, "dropoff.line1 must not be empty")
	wantRefusal(t, s.bookWithKey(t, ada, "tap", booking(later, dropoff)),
		http.StatusNotFound, "pickup address not found")
	s.addresses.put(ada, later, home)

	got := s.bookWithKey(t, ada, "tap", booking(later, dropoff))

	readOrder(t, got, http.StatusCreated)
}

func TestTheSameBookingSentTwiceAtOnceMakesOneOrder(t *testing.T) {
	const taps = 2
	var looking sync.WaitGroup
	looking.Add(taps)
	// The lookup holds each booking until all of them are past any check for an
	// earlier one, so only the database can tell them apart.
	s := serve(t, lookupFunc(func(context.Context, uuid.UUID, uuid.UUID) (orders.Address, error) {
		looking.Done()
		looking.Wait()
		return home, nil
	}))
	ada := uuid.NewV7()
	body := booking(uuid.NewV7(), dropoff)

	answers := make([]response, taps)
	var sending sync.WaitGroup
	for i := range answers {
		sending.Go(func() { answers[i] = s.bookWithKey(t, ada, "tap", body) })
	}
	sending.Wait()

	slices.SortFunc(answers, func(a, b response) int { return b.status - a.status })
	first := readOrder(t, answers[0], http.StatusCreated)
	if second := readOrder(t, answers[1], http.StatusOK); second != first {
		t.Errorf("orders = %+v and %+v, want one", first, second)
	}
	if published := s.created(t); len(published) != 1 {
		t.Errorf("published = %+v, want one order.created", published)
	}
}
