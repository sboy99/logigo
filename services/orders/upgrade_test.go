package orders_test

import (
	"crypto/ed25519"
	"net/http"
	"os"
	"testing"
	"testing/fstest"
	"uuid"

	"github.com/sboy99/logigo/platform/migrate"
	"github.com/sboy99/logigo/platform/servicetest"
	"github.com/sboy99/logigo/services/orders"
)

func TestOrdersBookedBeforeKeysSurviveTheUpgrade(t *testing.T) {
	const name = "migrations/00001_create_orders.sql"
	first, err := os.ReadFile(name)
	if err != nil {
		t.Fatalf("read the first migration: %v", err)
	}
	db := newDatabase(t)
	given := deps(t, db)
	if err := migrate.Up(t.Context(), db, fstest.MapFS{name: {Data: first}}, given.Logger); err != nil {
		t.Fatalf("migrate to the first version: %v", err)
	}
	// No released service is left that can book such orders, so they are
	// inserted. Two of one customer's, which must not share a key.
	ada := uuid.NewV7()
	ids := []uuid.UUID{uuid.NewV7(), uuid.NewV7()}
	for _, id := range ids {
		_, err := db.Exec(t.Context(), `INSERT INTO orders VALUES
			($1, $2, 'pending', 'a', '', 'b', 'c', 'IN', 'd', '', 'e', 'f', 'IN', 5000, 'INR')`, id, ada)
		if err != nil {
			t.Fatalf("insert an old order: %v", err)
		}
	}
	key := servicetest.NewKey(t)
	given.VerificationKey = key.Public().(ed25519.PublicKey)

	app, err := orders.New(t.Context(), given)

	if err != nil {
		t.Fatalf("new orders: %v", err)
	}
	url, _ := servicetest.Serve(t, given.Logger, app.Routes)
	s := service{url: url, key: key}
	for _, id := range ids {
		readOrder(t, s.callAs(t, ada, http.MethodGet, "/orders/"+id.String(), ""), http.StatusOK)
	}
}
