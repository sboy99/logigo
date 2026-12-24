package identity_test

import (
	"crypto"
	"crypto/ed25519"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
	"uuid"
)

// me calls GET /me with the Authorization header, or without one if it is "".
func (s service) me(t *testing.T, authorization string) response {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, s.url+"/me", nil)
	if err != nil {
		t.Fatalf("request: %v", err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET /me: %v", err)
	}
	defer res.Body.Close()

	raw, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	got := response{status: res.StatusCode, body: string(raw)}
	if err := json.Unmarshal(raw, &got.envelope); err != nil {
		t.Fatalf("body %q is not an envelope: %v", raw, err)
	}
	return got
}

func TestMeAnswersWithTheCallersOwnAccount(t *testing.T) {
	s := newService(t)
	s.registered(t, "bob@example.com")
	created := s.registered(t, "ada@example.com")
	session := s.loggedIn(t, "ada@example.com")

	// The scheme's case does not matter, by RFC 9110.
	for _, scheme := range []string{"Bearer", "bearer"} {
		got := s.me(t, scheme+" "+session.Token)

		if got.status != http.StatusOK || !got.Success {
			t.Fatalf("%s: response = %d %s, want a 200 success", scheme, got.status, got.body)
		}
		var own account
		if err := json.Unmarshal(got.Data, &own); err != nil {
			t.Fatalf("data: %v", err)
		}
		if own != created {
			t.Errorf("%s: account = %+v, want %+v", scheme, own, created)
		}
	}
}

// forge builds a token by hand, so that each thing wrong with it is chosen.
func forge(t *testing.T, alg string, claims map[string]any, sign func([]byte) []byte) string {
	t.Helper()

	encode := func(v any) string {
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal: %v", err)
		}
		return base64.RawURLEncoding.EncodeToString(raw)
	}
	text := encode(map[string]any{"alg": alg, "typ": "JWT"}) + "." + encode(claims)
	return text + "." + base64.RawURLEncoding.EncodeToString(sign([]byte(text)))
}

func signWith(t *testing.T, key ed25519.PrivateKey) func([]byte) []byte {
	t.Helper()

	return func(text []byte) []byte {
		signature, err := key.Sign(nil, text, crypto.Hash(0))
		if err != nil {
			t.Fatalf("sign: %v", err)
		}
		return signature
	}
}

// alter changes the character at index i of part of the token.
func alter(token string, part, i int) string {
	parts := strings.Split(token, ".")
	changed := []byte(parts[part])
	if i < 0 {
		i += len(changed)
	}
	if changed[i] == 'A' {
		changed[i] = 'B'
	} else {
		changed[i] = 'A'
	}
	parts[part] = string(changed)
	return strings.Join(parts, ".")
}

// nextCharacter changes the last character by one. A signature's last character
// has unused bits, so a lax decoder reads the same bytes from it.
func nextCharacter(token string) string {
	return token[:len(token)-1] + string(token[len(token)-1]+1)
}

func TestMeRefusesEveryTokenButAValidOne(t *testing.T) {
	s := newService(t)
	created := s.registered(t, "ada@example.com")
	valid := s.loggedIn(t, "ada@example.com").Token
	public := s.key.Public().(ed25519.PublicKey)

	signed := signWith(t, s.key)
	inAnHour := time.Now().Add(time.Hour).Unix()
	claims := map[string]any{"sub": created.ID, "exp": inAnHour}
	// The forger itself is sound, so a refusal below is about what was changed.
	if got := s.me(t, "Bearer "+forge(t, "EdDSA", claims, signed)); got.status != http.StatusOK {
		t.Fatalf("forged but valid token: response = %d %s, want 200", got.status, got.body)
	}

	tests := map[string]string{
		"no header":           "",
		"no scheme":           valid,
		"another scheme":      "Basic " + valid,
		"empty token":         "Bearer ",
		"not a token":         "Bearer not-a-token",
		"altered header":      "Bearer " + alter(valid, 0, 2),
		"altered claims":      "Bearer " + alter(valid, 1, 10),
		"altered signature":   "Bearer " + alter(valid, 2, 0),
		"altered last letter": "Bearer " + nextCharacter(valid),
		"no signature":        "Bearer " + valid[:strings.LastIndex(valid, ".")+1],
		"expired": "Bearer " + forge(t, "EdDSA",
			map[string]any{"sub": created.ID, "exp": time.Now().Add(-time.Second).Unix()}, signed),
		"no expiry": "Bearer " + forge(t, "EdDSA", map[string]any{"sub": created.ID}, signed),
		"wrong key": "Bearer " + forge(t, "EdDSA", claims, signWith(t, newSigningKey(t))),
		"unsigned":  "Bearer " + forge(t, "none", claims, func([]byte) []byte { return nil }),
		"HMAC with the public key": "Bearer " + forge(t, "HS256", claims, func(text []byte) []byte {
			mac := hmac.New(sha256.New, public)
			mac.Write(text)
			return mac.Sum(nil)
		}),
		"no user id": "Bearer " + forge(t, "EdDSA", map[string]any{"exp": inAnHour}, signed),
		"user id that is not a UUID": "Bearer " + forge(t, "EdDSA",
			map[string]any{"sub": "ada", "exp": inAnHour}, signed),
		"no such account": "Bearer " + forge(t, "EdDSA",
			map[string]any{"sub": uuid.NewV7().String(), "exp": inAnHour}, signed),
	}
	for name, authorization := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.me(t, authorization)

			const want = "missing or invalid token"
			if got.status != http.StatusUnauthorized || got.errorMessage() != want || string(got.Data) != "null" {
				t.Errorf("response = %d %s, want 401 %q", got.status, got.body, want)
			}
		})
	}
}
