package orders_test

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/sboy99/logigo/contracts/events"
	"github.com/sboy99/logigo/platform/dbtest"
	"github.com/sboy99/logigo/platform/messaging/membus"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/orders"
)

// databaseURLVar is the variable the program reads too. The tests use only its
// server and credentials: each makes a database of its own.
const databaseURLVar = "ORDERS_DATABASE_URL"

const (
	databaseTimeout = 30 * time.Second
	deliveryTimeout = 20 * time.Second
)

// newDatabase returns a pool on an empty database of the test's own.
func newDatabase(t *testing.T) *pgxpool.Pool {
	t.Helper()

	return dbtest.New(t, databaseURLVar, "orders_test_")
}

// lookupFunc is a fake address lookup.
type lookupFunc func(ctx context.Context, userID, addressID uuid.UUID) (orders.Address, error)

func (f lookupFunc) Address(ctx context.Context, userID, addressID uuid.UUID) (orders.Address, error) {
	return f(ctx, userID, addressID)
}

// addressBook is a fake address lookup holding what customers have saved.
type addressBook struct {
	mu    sync.Mutex
	saved map[[2]uuid.UUID]orders.Address
}

func (b *addressBook) Address(_ context.Context, userID, addressID uuid.UUID) (orders.Address, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	found, ok := b.saved[[2]uuid.UUID{userID, addressID}]
	if !ok {
		return orders.Address{}, orders.ErrAddressNotFound
	}
	return found, nil
}

// save keeps address for the user under a new id, which it returns.
func (b *addressBook) save(userID uuid.UUID, address orders.Address) uuid.UUID {
	id := uuid.NewV7()
	b.put(userID, id, address)
	return id
}

func (b *addressBook) put(userID, addressID uuid.UUID, address orders.Address) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.saved[[2]uuid.UUID{userID, addressID}] = address
}

func (b *addressBook) delete(userID, addressID uuid.UUID) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.saved, [2]uuid.UUID{userID, addressID})
}

type service struct {
	url       string
	db        *pgxpool.Pool
	logs      *servicetest.LogBuffer
	bus       *membus.Bus
	addresses *addressBook
	// key signs the tokens the service accepts. The service has its public
	// half only.
	key ed25519.PrivateKey
	// published collects the order.created events.
	published *collector
	// paid collects the order.paid events.
	paid *collector
}

// newService builds Orders on a new database, with an empty address book, and
// serves its routes.
func newService(t *testing.T, options ...membus.Option) service {
	t.Helper()

	book := &addressBook{saved: map[[2]uuid.UUID]orders.Address{}}
	s := serve(t, book, options...)
	s.addresses = book
	return s
}

// serve builds Orders on a new database with the lookup and serves its routes
// until the test ends.
func serve(t *testing.T, lookup orders.AddressLookup, options ...membus.Option) service {
	t.Helper()

	return serveOn(t, newDatabase(t), servicetest.NewKey(t), lookup, options...)
}

// serveOn is serve on a database and with a key the test chooses.
func serveOn(t *testing.T, db *pgxpool.Pool, key ed25519.PrivateKey,
	lookup orders.AddressLookup, options ...membus.Option) service {
	t.Helper()

	logger, logs := servicetest.NewLogger()
	bus := membus.New(logger, options...)
	published := &collector{}
	if err := bus.Subscribe(events.OrderCreatedTopic, published.collect); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	paid := &collector{}
	if err := bus.Subscribe(events.OrderPaidTopic, paid.collect); err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	app, err := orders.New(t.Context(), orders.Deps{
		DB:              db,
		Publisher:       bus,
		Subscriber:      bus,
		Addresses:       lookup,
		VerificationKey: key.Public().(ed25519.PublicKey),
		Logger:          logger,
	})
	if err != nil {
		t.Fatalf("new orders: %v", err)
	}

	url, _ := servicetest.Serve(t, logger, app.Routes)

	return service{url: url, db: db, logs: logs, bus: bus, key: key, published: published, paid: paid}
}

type collector struct {
	mu       sync.Mutex
	payloads [][]byte
}

func (c *collector) collect(_ context.Context, payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.payloads = append(c.payloads, payload)
	return nil
}

// close waits for the bus to finish its deliveries and closes it.
func (s service) close(t *testing.T) {
	t.Helper()

	ctx, cancel := context.WithTimeout(t.Context(), deliveryTimeout)
	defer cancel()
	if err := s.bus.Close(ctx); err != nil {
		t.Fatalf("close the bus: %v", err)
	}
}

// publish puts an event on the bus, as another service would.
func (s service) publish(t *testing.T, topic, eventID string, payload []byte) {
	t.Helper()

	if err := s.bus.Publish(t.Context(), topic, eventID, payload); err != nil {
		t.Fatalf("publish: %v", err)
	}
}

// created waits for the bus to finish its deliveries and returns every
// order.created it carried. It closes the bus, so no booking may follow.
func (s service) created(t *testing.T) []events.OrderCreated {
	t.Helper()

	s.close(t)
	return decoded[events.OrderCreated](t, s.published)
}

// paidOrders is created for order.paid.
func (s service) paidOrders(t *testing.T) []events.OrderPaid {
	t.Helper()

	s.close(t)
	return decoded[events.OrderPaid](t, s.paid)
}

// decoded returns the events the collector holds.
func decoded[E any](t *testing.T, c *collector) []E {
	t.Helper()

	c.mu.Lock()
	defer c.mu.Unlock()
	got := []E{}
	for _, payload := range slices.Clone(c.payloads) {
		var event E
		if err := json.Unmarshal(payload, &event); err != nil {
			t.Fatalf("unmarshal %s: %v", payload, err)
		}
		got = append(got, event)
	}
	return got
}

type response struct {
	status int
	body   string
	servicetest.Envelope
}

// call sends body to path with the Authorization header, or without one if it is
// "", and with any headers. A booking sent with none gets a key of its own.
func (s service) call(t *testing.T, method, path, authorization, body string, headers ...http.Header) response {
	t.Helper()

	if method == http.MethodPost && len(headers) == 0 {
		headers = []http.Header{keyed(uuid.NewV7().String())}
	}
	status, raw, got := servicetest.Call(t, method, s.url+path, authorization, body, headers...)
	return response{status: status, body: raw, Envelope: got}
}

// keyed is the header that gives a booking its idempotency key.
func keyed(key string) http.Header {
	return http.Header{"Idempotency-Key": {key}}
}

// callAs calls path with a valid token of the user's.
func (s service) callAs(t *testing.T, userID uuid.UUID, method, path, body string,
	headers ...http.Header) response {
	t.Helper()

	return s.call(t, method, path, "Bearer "+servicetest.Token(t, s.key, userID, time.Hour), body, headers...)
}

type address struct {
	Line1       string `json:"line1"`
	Line2       string `json:"line2"`
	City        string `json:"city"`
	PostalCode  string `json:"postal_code"`
	CountryCode string `json:"country_code"`
}

type order struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Pickup    address   `json:"pickup"`
	Dropoff   address   `json:"dropoff"`
	Amount    int64     `json:"amount"`
	Currency  string    `json:"currency"`
	CreatedAt time.Time `json:"created_at"`
}

// readOrder decodes the order in a response that succeeded with status.
func readOrder(t *testing.T, got response, status int) order {
	t.Helper()

	if got.status != status || !got.Success {
		t.Fatalf("response = %d %s, want a %d success", got.status, got.body, status)
	}
	var data order
	if err := json.Unmarshal(got.Data, &data); err != nil {
		t.Fatalf("data: %v", err)
	}
	return data
}

// wantRefusal checks that a request failed with status and message.
func wantRefusal(t *testing.T, got response, status int, message string) {
	t.Helper()

	if got.status != status || got.ErrorMessage() != message || string(got.Data) != "null" {
		t.Errorf("response = %d %s, want %d %q", got.status, got.body, status, message)
	}
}

// home is a saved pickup address.
var home = orders.Address{Line1: "12 Park Street", Line2: "Flat 3", City: "Kolkata",
	PostalCode: "700016", CountryCode: "IN"}

const dropoff = `{"line1":"5 Camac Street","city":"Kolkata","postal_code":"700017","country_code":"IN"}`

// booking is the body that books a delivery from the saved address to to.
func booking(addressID uuid.UUID, to string) string {
	return `{"pickup_address_id":"` + addressID.String() + `","dropoff":` + to + `}`
}

// book books a delivery from the saved address and returns the new order.
func (s service) book(t *testing.T, userID, addressID uuid.UUID) order {
	t.Helper()

	got := s.callAs(t, userID, http.MethodPost, "/orders", booking(addressID, dropoff))
	return readOrder(t, got, http.StatusCreated)
}

// marshal returns value as JSON.
func marshal(t *testing.T, value any) string {
	t.Helper()

	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(encoded)
}
