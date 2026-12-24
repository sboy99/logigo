package identity_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"uuid"
)

const testPassword = "correct horse battery staple"

type account struct {
	ID    string `json:"id"`
	Email string `json:"email"`
}

func TestRegisterCreatesAnAccount(t *testing.T) {
	s := newService(t)

	got := s.register(t, "ada@example.com", testPassword)

	if got.Status != http.StatusCreated || !got.Success || got.Error != nil {
		t.Fatalf("response = %d %s, want a 201 success", got.Status, got.Body)
	}
	var created account
	if err := json.Unmarshal(got.Data, &created); err != nil {
		t.Fatalf("data: %v", err)
	}
	if _, err := uuid.Parse(created.ID); err != nil {
		t.Errorf("id = %q, want a UUID", created.ID)
	}
	if created.Email != "ada@example.com" {
		t.Errorf("email = %q, want ada@example.com", created.Email)
	}
}

func TestRegisterNormalisesTheEmail(t *testing.T) {
	s := newService(t)

	got := s.register(t, " \t Ada@Example.COM \n", testPassword)

	if got.Status != http.StatusCreated {
		t.Fatalf("response = %d %s, want 201", got.Status, got.Body)
	}
	var created account
	if err := json.Unmarshal(got.Data, &created); err != nil {
		t.Fatalf("data: %v", err)
	}
	if created.Email != "ada@example.com" {
		t.Errorf("email = %q, want ada@example.com", created.Email)
	}
}

func TestRegisterAcceptsPasswordsOf8To128Characters(t *testing.T) {
	s := newService(t)

	passwords := map[string]string{
		"shortest":  "12345678",
		"longest":   strings.Repeat("a", 128),
		"multibyte": strings.Repeat("\U0001F511", 128),
		"spaces":    "        ",
	}
	for name, password := range passwords {
		got := s.register(t, name+"@example.com", password)

		if got.Status != http.StatusCreated {
			t.Errorf("%s: response = %d %s, want 201", name, got.Status, got.Body)
		}
	}
}

func TestRegisterRefusesBadInput(t *testing.T) {
	s := newService(t)

	const (
		badEmail    = "email is not a valid address"
		badPassword = "password must be 8 to 128 characters"
		badBody     = "body must be a JSON object with an email and a password"
		bigBody     = "body is too large"
	)
	body := func(email, password string) string {
		encoded, err := json.Marshal(map[string]string{"email": email, "password": password})
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return string(encoded)
	}
	tests := []struct {
		name string
		body string
		want string
	}{
		{"no email", body("", testPassword), badEmail},
		{"blank email", body("   ", testPassword), badEmail},
		{"email without @", body("ada.example.com", testPassword), badEmail},
		{"email without domain", body("ada@", testPassword), badEmail},
		{"email with a display name", body("Ada <ada@example.com>", testPassword), badEmail},
		{"email with a space", body("ada lovelace@example.com", testPassword), badEmail},
		{"email with a NUL", body("ada\x00@example.com", testPassword), badEmail},
		{"two emails", body("ada@example.com,bob@example.com", testPassword), badEmail},
		{"email too long", body(strings.Repeat("a", 243)+"@example.com", testPassword), badEmail},
		{"no password", body("ada@example.com", ""), badPassword},
		{"password too short", body("ada@example.com", "1234567"), badPassword},
		{"short multibyte password", body("ada@example.com", strings.Repeat("\U0001F511", 7)), badPassword},
		{"password too long", body("ada@example.com", strings.Repeat("a", 129)), badPassword},
		{"empty body", "", badBody},
		{"not JSON", "email=ada@example.com", badBody},
		{"truncated JSON", `{"email":"ada@example.com"`, badBody},
		{"a second value", body("ada@example.com", testPassword) + "{}", badBody},
		{"not an object", `["ada@example.com"]`, badBody},
		{"wrong type", `{"email":"ada@example.com","password":12345678}`, badBody},
		{"oversized", body("ada@example.com", strings.Repeat("a", 10_000)), bigBody},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := s.post(t, "/register", test.body)

			if got.Status != http.StatusBadRequest || got.Success || string(got.Data) != "null" {
				t.Errorf("response = %d %s, want a 400 failure", got.Status, got.Body)
			}
			if got.ErrorMessage() != test.want {
				t.Errorf("error = %q, want %q", got.ErrorMessage(), test.want)
			}
		})
	}
}

const emailTaken = "email is already registered"

func TestRegisterRefusesADuplicateEmailInAnyCase(t *testing.T) {
	s := newService(t)
	if first := s.register(t, "ada@example.com", testPassword); first.Status != http.StatusCreated {
		t.Fatalf("first response = %d %s, want 201", first.Status, first.Body)
	}

	for _, email := range []string{"ada@example.com", " ADA@Example.com "} {
		got := s.register(t, email, "another password")

		if got.Status != http.StatusConflict || got.ErrorMessage() != emailTaken {
			t.Errorf("%q: response = %d %s, want 409 %q", email, got.Status, got.Body, emailTaken)
		}
	}
}

func TestConcurrentRegistrationsOfOneEmailCreateOneAccount(t *testing.T) {
	s := newService(t)
	const attempts = 10

	start := make(chan struct{})
	statuses := make(chan int, attempts)
	for range attempts {
		go func() {
			<-start
			statuses <- s.register(t, "ada@example.com", testPassword).Status
		}()
	}
	close(start)

	count := map[int]int{}
	for range attempts {
		count[<-statuses]++
	}
	if count[http.StatusCreated] != 1 || count[http.StatusConflict] != attempts-1 {
		t.Errorf("statuses = %v, want one 201 and %d 409s", count, attempts-1)
	}
}

func TestRegisterLogsUnexpectedFailuresAndHidesThem(t *testing.T) {
	s := newService(t)
	s.db.Close()

	got := s.register(t, "ada@example.com", testPassword)

	if got.Status != http.StatusInternalServerError || got.ErrorMessage() != "something went wrong" {
		t.Errorf("response = %d %s, want a generic 500", got.Status, got.Body)
	}
	logs := s.logs.String()
	if !strings.Contains(logs, "closed pool") {
		t.Errorf("log = %s, want the cause", logs)
	}
	if strings.Contains(logs, testPassword) || strings.Contains(logs, "$argon2id$") {
		t.Errorf("log = %s, must not hold the password or its hash", logs)
	}
}

func TestPasswordAppearsInNoResponseOrLog(t *testing.T) {
	s := newService(t)

	replies := []response{
		s.register(t, "ada@example.com", testPassword),
		s.register(t, "ada@example.com", testPassword),
		s.register(t, "not an email", testPassword),
		s.post(t, "/register", `{"password":"`+testPassword+`",`),
	}

	for _, got := range replies {
		if strings.Contains(got.Body, testPassword) || strings.Contains(got.Body, "$argon2id$") {
			t.Errorf("body = %s, must not hold the password or its hash", got.Body)
		}
	}
	if logs := s.logs.String(); strings.Contains(logs, testPassword) || strings.Contains(logs, "$argon2id$") {
		t.Errorf("log = %s, must not hold the password or its hash", logs)
	}
}
