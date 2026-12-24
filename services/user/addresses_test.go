package user_test

import (
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"
)

type address struct {
	ID          string `json:"id"`
	Label       string `json:"label"`
	Line1       string `json:"line1"`
	Line2       string `json:"line2"`
	City        string `json:"city"`
	PostalCode  string `json:"postal_code"`
	CountryCode string `json:"country_code"`
}

const home = `{"label":"Home","line1":"12 Park Street","line2":"Flat 3","city":"Kolkata",` +
	`"postal_code":"700016","country_code":"IN"}`

// register gives a new user a profile and returns their id. It closes the bus,
// so it can be used once per service: see newCustomers for more than one.
func (s service) register(t *testing.T) uuid.UUID {
	t.Helper()

	return s.newCustomers(t, 1)[0]
}

// newCustomers gives count new users a profile each and returns their ids.
func (s service) newCustomers(t *testing.T, count int) []uuid.UUID {
	t.Helper()

	ids := make([]uuid.UUID, count)
	for i := range ids {
		event := registration("ada@example.com")
		s.publishEvent(t, event)
		ids[i] = event.UserID
	}
	s.close(t)
	return ids
}

// callAs calls path with a valid token of the user's.
func (s service) callAs(t *testing.T, userID uuid.UUID, method, path, body string) response {
	t.Helper()

	return s.call(t, method, path, "Bearer "+token(t, s.key, userID, time.Hour), body)
}

// readData decodes the data of a response that succeeded with status.
func readData[T any](t *testing.T, got response, status int) T {
	t.Helper()

	if got.status != status || !got.Success {
		t.Fatalf("response = %d %s, want a %d success", got.status, got.body, status)
	}
	var data T
	if err := json.Unmarshal(got.Data, &data); err != nil {
		t.Fatalf("data: %v", err)
	}
	return data
}

// wantRefusal checks that a request failed with status and message.
func wantRefusal(t *testing.T, got response, status int, message string) {
	t.Helper()

	if got.status != status || got.errorMessage() != message || string(got.Data) != "null" {
		t.Errorf("response = %d %s, want %d %q", got.status, got.body, status, message)
	}
}

func TestASavedAddressCanBeViewedAndListed(t *testing.T) {
	s := newService(t)
	ada := s.register(t)

	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)

	want := address{ID: saved.ID, Label: "Home", Line1: "12 Park Street", Line2: "Flat 3",
		City: "Kolkata", PostalCode: "700016", CountryCode: "IN"}
	if _, err := uuid.Parse(saved.ID); err != nil || saved != want {
		t.Fatalf("saved = %+v, want %+v with an id", saved, want)
	}
	viewed := readData[address](t, s.callAs(t, ada, http.MethodGet, "/addresses/"+saved.ID, ""), http.StatusOK)
	if viewed != want {
		t.Errorf("viewed = %+v, want %+v", viewed, want)
	}
	listed := readData[[]address](t, s.callAs(t, ada, http.MethodGet, "/addresses", ""), http.StatusOK)
	if len(listed) != 1 || listed[0] != want {
		t.Errorf("listed = %+v, want only %+v", listed, want)
	}
}

func TestAddressesAreListedOldestFirst(t *testing.T) {
	s := newService(t)
	ada := s.register(t)

	empty := s.callAs(t, ada, http.MethodGet, "/addresses", "")
	if readData[[]address](t, empty, http.StatusOK); string(empty.Data) != "[]" {
		t.Errorf("data = %s, want an empty list", empty.Data)
	}

	var want []address
	for _, label := range []string{"Home", "Work", "Parents"} {
		body := `{"label":"` + label + `","line1":"1 Main Road","city":"Pune","postal_code":"411001","country_code":"IN"}`
		want = append(want, readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", body), http.StatusCreated))
	}

	got := readData[[]address](t, s.callAs(t, ada, http.MethodGet, "/addresses", ""), http.StatusOK)
	if !slices.Equal(got, want) {
		t.Errorf("listed = %+v, want %+v", got, want)
	}
}

// addressWith returns the body of an acceptable address with one field replaced.
func addressWith(t *testing.T, field string, value any) string {
	t.Helper()

	fields := map[string]any{}
	if err := json.Unmarshal([]byte(home), &fields); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	fields[field] = value
	body, err := json.Marshal(fields)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return string(body)
}

func TestAnAddressIsSavedTrimmed(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	body := `{"label":"  Home ","line1":"\t12 Park Street\n","line2":"   ","city":" Kolkata ",` +
		`"postal_code":" 700016 ","country_code":" in "}`

	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", body), http.StatusCreated)

	want := address{ID: saved.ID, Label: "Home", Line1: "12 Park Street",
		City: "Kolkata", PostalCode: "700016", CountryCode: "IN"}
	if saved != want {
		t.Errorf("saved = %+v, want %+v", saved, want)
	}
}

func TestEveryFieldIsAcceptedAtItsLongest(t *testing.T) {
	s := newService(t)
	ada := s.register(t)

	// Characters are counted, not bytes: each of these takes several.
	for field, length := range map[string]int{
		"label": 50, "line1": 200, "line2": 200, "city": 100, "postal_code": 20,
	} {
		body := addressWith(t, field, strings.Repeat("é", length))
		readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", body), http.StatusCreated)
	}
}

func TestAnUnacceptableAddressIsRefusedNamingTheField(t *testing.T) {
	s := newService(t)
	ada := s.register(t)

	tests := map[string]struct {
		field   string
		value   any
		message string
	}{
		"no label":          {"label", nil, "label must not be empty"},
		"blank label":       {"label", "   ", "label must not be empty"},
		"long label":        {"label", strings.Repeat("a", 51), "label must be at most 50 characters"},
		"no first line":     {"line1", "", "line1 must not be empty"},
		"long first line":   {"line1", strings.Repeat("a", 201), "line1 must be at most 200 characters"},
		"long second line":  {"line2", strings.Repeat("a", 201), "line2 must be at most 200 characters"},
		"no city":           {"city", "", "city must not be empty"},
		"long city":         {"city", strings.Repeat("a", 101), "city must be at most 100 characters"},
		"no postal code":    {"postal_code", "", "postal_code must not be empty"},
		"long postal code":  {"postal_code", strings.Repeat("1", 21), "postal_code must be at most 20 characters"},
		"no country code":   {"country_code", "", "country_code must be two letters"},
		"one letter":        {"country_code", "I", "country_code must be two letters"},
		"three letters":     {"country_code", "IND", "country_code must be two letters"},
		"not letters":       {"country_code", "1N", "country_code must be two letters"},
		"not Latin letters": {"country_code", "é", "country_code must be two letters"},
		// Upper-casing turns these into Latin letters.
		"a long s":            {"country_code", "ſa", "country_code must be two letters"},
		"a dotless i":         {"country_code", "ın", "country_code must be two letters"},
		"a null character":    {"city", "Kol\x00kata", "city must not contain control characters"},
		"a line break inside": {"line1", "12\nPark Street", "line1 must not contain control characters"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, ada, http.MethodPost, "/addresses", addressWith(t, test.field, test.value))

			wantRefusal(t, got, http.StatusBadRequest, test.message)
		})
	}

	listed := s.callAs(t, ada, http.MethodGet, "/addresses", "")
	if len(readData[[]address](t, listed, http.StatusOK)) != 0 {
		t.Errorf("listed = %s, want none saved", listed.Data)
	}
}

func TestAnUnreadableAddressBodyIsRefused(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	const notAddress = "body must be a JSON object with an address's fields as strings"

	tests := map[string]struct{ body, message string }{
		"empty":             {"", notAddress},
		"not JSON":          {"{", notAddress},
		"an array":          {"[]", notAddress},
		"a number as label": {addressWith(t, "label", 5), "label must be a string"},
		"an object as city": {addressWith(t, "city", map[string]any{}), "city must be a string"},
		"two objects":       {home + home, notAddress},
		"too large":         {addressWith(t, "line1", strings.Repeat("a", 9000)), "body is too large"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.callAs(t, ada, http.MethodPost, "/addresses", test.body)

			wantRefusal(t, got, http.StatusBadRequest, test.message)
		})
	}
}

func TestAddressesAreNotReadyBeforeTheProfile(t *testing.T) {
	s := newService(t)
	nobody := uuid.NewV7()

	wantRefusal(t, s.callAs(t, nobody, http.MethodPost, "/addresses", home), http.StatusNotFound, "not ready yet")
	wantRefusal(t, s.callAs(t, nobody, http.MethodGet, "/addresses", ""), http.StatusNotFound, "not ready yet")
	wantRefusal(t, s.callAs(t, nobody, http.MethodGet, "/addresses/"+uuid.NewV7().String(), ""),
		http.StatusNotFound, "address not found")
}

func TestACustomerSeesOnlyTheirOwnAddresses(t *testing.T) {
	s := newService(t)
	customers := s.newCustomers(t, 2)
	ada, bob := customers[0], customers[1]
	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)

	// Another's id looks just like one that does not exist.
	for name, id := range map[string]string{
		"another's": saved.ID, "unknown": uuid.NewV7().String(), "not a UUID": "home",
	} {
		t.Run(name, func(t *testing.T) {
			path := "/addresses/" + id
			for method, body := range map[string]string{
				http.MethodGet: "", http.MethodPut: office, http.MethodDelete: "",
			} {
				wantRefusal(t, s.callAs(t, bob, method, path, body), http.StatusNotFound, "address not found")
			}
		})
	}
	listed := s.callAs(t, bob, http.MethodGet, "/addresses", "")
	if len(readData[[]address](t, listed, http.StatusOK)) != 0 {
		t.Errorf("listed = %s, want none of another's", listed.Data)
	}
	kept := readData[address](t, s.callAs(t, ada, http.MethodGet, "/addresses/"+saved.ID, ""), http.StatusOK)
	if kept != saved {
		t.Errorf("kept = %+v, want it unchanged as %+v", kept, saved)
	}
}

const office = `{"label":"Office","line1":"5 Camac Street","city":"Kolkata",` +
	`"postal_code":"700017","country_code":"IN"}`

func TestAnEditedAddressIsReturnedAndSeenAgain(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	first := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	second := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)

	edited := readData[address](t, s.callAs(t, ada, http.MethodPut, "/addresses/"+first.ID, office), http.StatusOK)

	// The whole address is replaced, so the second line that was left out goes.
	want := address{ID: first.ID, Label: "Office", Line1: "5 Camac Street",
		City: "Kolkata", PostalCode: "700017", CountryCode: "IN"}
	if edited != want {
		t.Errorf("edited = %+v, want %+v", edited, want)
	}
	viewed := readData[address](t, s.callAs(t, ada, http.MethodGet, "/addresses/"+first.ID, ""), http.StatusOK)
	if viewed != want {
		t.Errorf("viewed = %+v, want %+v", viewed, want)
	}
	// It keeps its place, and the other address is as it was.
	listed := readData[[]address](t, s.callAs(t, ada, http.MethodGet, "/addresses", ""), http.StatusOK)
	if !slices.Equal(listed, []address{want, second}) {
		t.Errorf("listed = %+v, want %+v then %+v", listed, want, second)
	}
}

func TestADeletedAddressIsGone(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	doomed := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	kept := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", office), http.StatusCreated)

	deleted := s.callAs(t, ada, http.MethodDelete, "/addresses/"+doomed.ID, "")

	if deleted.status != http.StatusOK || !deleted.Success || string(deleted.Data) != "null" {
		t.Errorf("response = %d %s, want a 200 success with no data", deleted.status, deleted.body)
	}
	path := "/addresses/" + doomed.ID
	for _, method := range []string{http.MethodGet, http.MethodDelete} {
		wantRefusal(t, s.callAs(t, ada, method, path, ""), http.StatusNotFound, "address not found")
	}
	wantRefusal(t, s.callAs(t, ada, http.MethodPut, path, home), http.StatusNotFound, "address not found")
	listed := readData[[]address](t, s.callAs(t, ada, http.MethodGet, "/addresses", ""), http.StatusOK)
	if !slices.Equal(listed, []address{kept}) {
		t.Errorf("listed = %+v, want only %+v", listed, kept)
	}
}

func TestAnEditFollowsTheRulesOfAdding(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	saved := readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	path := "/addresses/" + saved.ID

	tests := map[string]struct{ body, message string }{
		"blank label":  {addressWith(t, "label", "  "), "label must not be empty"},
		"long city":    {addressWith(t, "city", strings.Repeat("a", 101)), "city must be at most 100 characters"},
		"country code": {addressWith(t, "country_code", "IND"), "country_code must be two letters"},
		"not JSON":     {"{", "body must be a JSON object with an address's fields as strings"},
		"too large":    {addressWith(t, "line1", strings.Repeat("a", 9000)), "body is too large"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			wantRefusal(t, s.callAs(t, ada, http.MethodPut, path, test.body), http.StatusBadRequest, test.message)
		})
	}
	viewed := readData[address](t, s.callAs(t, ada, http.MethodGet, path, ""), http.StatusOK)
	if viewed != saved {
		t.Errorf("viewed = %+v, want it unchanged as %+v", viewed, saved)
	}

	trimmed := readData[address](t,
		s.callAs(t, ada, http.MethodPut, path, addressWith(t, "country_code", " gb ")), http.StatusOK)
	if trimmed.CountryCode != "GB" {
		t.Errorf("country_code = %q, want GB", trimmed.CountryCode)
	}
}

func TestDeletingAnAddressFreesAPlaceUnderTheLimit(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	var saved address
	for range 20 {
		saved = readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	}

	readData[any](t, s.callAs(t, ada, http.MethodDelete, "/addresses/"+saved.ID, ""), http.StatusOK)

	readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	wantRefusal(t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusConflict, addressLimitMessage)
}

const addressLimitMessage = "you can save at most 20 addresses"

func TestACustomerCanSaveTwentyAddressesAndNoMore(t *testing.T) {
	s := newService(t)
	customers := s.newCustomers(t, 2)
	ada, bob := customers[0], customers[1]
	for range 20 {
		readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	}

	wantRefusal(t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusConflict, addressLimitMessage)

	listed := s.callAs(t, ada, http.MethodGet, "/addresses", "")
	if count := len(readData[[]address](t, listed, http.StatusOK)); count != 20 {
		t.Errorf("listed %d addresses, want 20", count)
	}
	// The limit is each customer's own.
	readData[address](t, s.callAs(t, bob, http.MethodPost, "/addresses", home), http.StatusCreated)
}

func TestTheLimitHoldsWhenAddressesAreAddedAtOnce(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	authorization := "Bearer " + token(t, s.key, ada, time.Hour)
	for range 15 {
		readData[address](t, s.callAs(t, ada, http.MethodPost, "/addresses", home), http.StatusCreated)
	}

	const attempts = 30
	statuses := make(chan int, attempts)
	var ready sync.WaitGroup
	start := make(chan struct{})
	for range attempts {
		ready.Go(func() {
			<-start
			// Not s.call, which may stop the test from this goroutine.
			req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, s.url+"/addresses", strings.NewReader(home))
			if err != nil {
				t.Errorf("request: %v", err)
				return
			}
			req.Header.Set("Authorization", authorization)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Errorf("POST /addresses: %v", err)
				return
			}
			defer res.Body.Close()
			statuses <- res.StatusCode
		})
	}
	close(start)
	ready.Wait()
	close(statuses)

	counts := map[int]int{}
	for status := range statuses {
		counts[status]++
	}
	want := map[int]int{http.StatusCreated: 5, http.StatusConflict: attempts - 5}
	if !maps.Equal(counts, want) {
		t.Errorf("statuses = %v, want %v", counts, want)
	}
	listed := s.callAs(t, ada, http.MethodGet, "/addresses", "")
	if count := len(readData[[]address](t, listed, http.StatusOK)); count != 20 {
		t.Errorf("listed %d addresses, want 20", count)
	}
}

var addressRequests = map[string]struct{ method, path, body string }{
	"add":    {http.MethodPost, "/addresses", home},
	"list":   {http.MethodGet, "/addresses", ""},
	"view":   {http.MethodGet, "/addresses/01890000-0000-7000-8000-000000000000", ""},
	"edit":   {http.MethodPut, "/addresses/01890000-0000-7000-8000-000000000000", home},
	"delete": {http.MethodDelete, "/addresses/01890000-0000-7000-8000-000000000000", ""},
}

func TestAddressesRefuseEveryTokenButAValidOne(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	authorizations := map[string]string{
		"no header":   "",
		"not a token": "Bearer not-a-token",
		"expired":     "Bearer " + token(t, s.key, ada, -time.Second),
		"wrong key":   "Bearer " + token(t, newKey(t), ada, time.Hour),
	}

	for action, request := range addressRequests {
		for name, authorization := range authorizations {
			t.Run(action+" with "+name, func(t *testing.T) {
				got := s.call(t, request.method, request.path, authorization, request.body)

				wantRefusal(t, got, http.StatusUnauthorized, "missing or invalid token")
			})
		}
	}
}

func TestAnUnexpectedFailureIsGenericToTheClientAndLoggedInDetail(t *testing.T) {
	s := newService(t)
	ada := s.register(t)
	s.db.Close() // every query now fails

	for action, request := range addressRequests {
		t.Run(action, func(t *testing.T) {
			got := s.callAs(t, ada, request.method, request.path, request.body)

			wantRefusal(t, got, http.StatusInternalServerError, "something went wrong")
			logged := strings.Join(s.errorLines(), "")
			if !strings.Contains(logged, action+" address") || !strings.Contains(logged, "closed pool") {
				t.Errorf("errors = %s, want the %s failure and its cause", logged, action)
			}
		})
	}
}
