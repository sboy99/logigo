package identity_test

import (
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
)

type login struct {
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expires_at"`
}

func (s service) login(t *testing.T, email, password string) response {
	t.Helper()

	body, err := json.Marshal(map[string]string{"email": email, "password": password})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return s.post(t, "/login", string(body))
}

// registered registers an account and returns it.
func (s service) registered(t *testing.T, email string) account {
	t.Helper()

	got := s.register(t, email, testPassword)
	if got.Status != http.StatusCreated {
		t.Fatalf("register = %d %s, want 201", got.Status, got.Body)
	}
	var created account
	if err := json.Unmarshal(got.Data, &created); err != nil {
		t.Fatalf("data: %v", err)
	}
	return created
}

// loggedIn logs a registered account in.
func (s service) loggedIn(t *testing.T, email string) login {
	t.Helper()

	got := s.login(t, email, testPassword)
	if got.Status != http.StatusOK || !got.Success {
		t.Fatalf("login = %d %s, want a 200 success", got.Status, got.Body)
	}
	var session login
	if err := json.Unmarshal(got.Data, &session); err != nil {
		t.Fatalf("data: %v", err)
	}
	return session
}

// decodeSegment decodes one base64url JSON part of a token.
func decodeSegment(t *testing.T, segment string) map[string]any {
	t.Helper()

	raw, err := base64.RawURLEncoding.DecodeString(segment)
	if err != nil {
		t.Fatalf("segment: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("segment %s: %v", raw, err)
	}
	return decoded
}

// The token is read with the standard library alone, as a second opinion on the
// library that wrote it.
func TestLoginAnswersWithAnEd25519TokenLastingOneHour(t *testing.T) {
	s := newService(t)
	created := s.registered(t, "ada@example.com")
	before := time.Now().Truncate(time.Second)

	session := s.loggedIn(t, "ada@example.com")

	after := time.Now()
	parts := strings.Split(session.Token, ".")
	if len(parts) != 3 {
		t.Fatalf("token = %q, want a JWT", session.Token)
	}
	if alg := decodeSegment(t, parts[0])["alg"]; alg != "EdDSA" {
		t.Errorf("alg = %v, want EdDSA", alg)
	}
	signature, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil {
		t.Fatalf("signature: %v", err)
	}
	public := s.key.Public().(ed25519.PublicKey)
	if !ed25519.Verify(public, []byte(parts[0]+"."+parts[1]), signature) {
		t.Error("the signature does not verify with the signing key")
	}

	claims := decodeSegment(t, parts[1])
	if claims["sub"] != created.ID {
		t.Errorf("sub = %v, want %s", claims["sub"], created.ID)
	}
	expires, _ := claims["exp"].(float64)
	if int64(expires) != session.ExpiresAt.Unix() {
		t.Errorf("exp = %v, want expires_at %v", claims["exp"], session.ExpiresAt)
	}
	if session.ExpiresAt.Before(before.Add(time.Hour)) || session.ExpiresAt.After(after.Add(time.Hour)) {
		t.Errorf("expires_at = %v, want an hour from now", session.ExpiresAt)
	}
}

func TestLoginNormalisesTheEmail(t *testing.T) {
	s := newService(t)
	s.registered(t, "ada@example.com")

	s.loggedIn(t, " \t Ada@Example.COM \n")
}

func TestLoginAnswersAWrongPasswordAndAnUnknownEmailAlike(t *testing.T) {
	s := newService(t)
	s.registered(t, "ada@example.com")

	wrongPassword := s.login(t, "ada@example.com", "not the password")
	unknownEmail := s.login(t, "bob@example.com", testPassword)

	const want = `{"success":false,"data":null,"error":"email or password is wrong"}` + "\n"
	for name, got := range map[string]response{"wrong password": wrongPassword, "unknown email": unknownEmail} {
		if got.Status != http.StatusUnauthorized || got.Body != want {
			t.Errorf("%s: response = %d %s, want 401 %s", name, got.Status, got.Body, want)
		}
	}
}

func TestLoginRefusesBadInput(t *testing.T) {
	s := newService(t)

	tests := []struct {
		name string
		body string
		want string
	}{
		{"not JSON", "email=ada@example.com", "body must be a JSON object with an email and a password"},
		{"oversized", `{"password":"` + strings.Repeat("a", 10_000) + `"}`, "body is too large"},
		{"no email", `{"password":"` + testPassword + `"}`, "email is not a valid address"},
		{"email with a NUL", `{"email":"ada\u0000@example.com","password":"` + testPassword + `"}`, "email is not a valid address"},
		{"no password", `{"email":"ada@example.com"}`, "password must be 8 to 128 characters"},
		{"password too long", `{"email":"ada@example.com","password":"` + strings.Repeat("a", 129) + `"}`, "password must be 8 to 128 characters"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := s.post(t, "/login", test.body)

			if got.Status != http.StatusBadRequest || got.ErrorMessage() != test.want {
				t.Errorf("response = %d %s, want 400 %q", got.Status, got.Body, test.want)
			}
		})
	}
}
