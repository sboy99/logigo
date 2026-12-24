package user_test

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
	"uuid"

	"github.com/sboy99/logigo/platform/servicetest"
)

type profile struct {
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}

// readProfile decodes a successful GET /profile.
func readProfile(t *testing.T, got response) profile {
	t.Helper()

	if got.Status != http.StatusOK || !got.Success {
		t.Fatalf("response = %d %s, want a 200 success", got.Status, got.Body)
	}
	var data profile
	if err := json.Unmarshal(got.Data, &data); err != nil {
		t.Fatalf("data: %v", err)
	}
	return data
}

func TestRegistrationCreatesAProfileThatCanBeRead(t *testing.T) {
	s := newService(t)
	event := registration("ada@example.com")
	before := time.Now().Add(-time.Minute)

	s.publishEvent(t, event)
	s.close(t)

	got := readProfile(t, s.profileOf(t, event.UserID))
	if got.UserID != event.UserID.String() || got.Email != "ada@example.com" {
		t.Errorf("profile = %+v, want user %s with ada@example.com", got, event.UserID)
	}
	// The database's clock sets it, so allow that to differ from this one.
	if got.CreatedAt.Before(before) || got.CreatedAt.After(time.Now().Add(time.Minute)) {
		t.Errorf("created_at = %v, want about now", got.CreatedAt)
	}
}

func TestProfileIsNotReadyBeforeTheRegistrationArrives(t *testing.T) {
	s := newService(t)

	got := s.profileOf(t, uuid.NewV7())

	if got.Status != http.StatusNotFound || got.ErrorMessage() != "not ready yet" || string(got.Data) != "null" {
		t.Errorf(`response = %d %s, want 404 "not ready yet"`, got.Status, got.Body)
	}
}

func TestProfileRefusesEveryTokenButAValidOne(t *testing.T) {
	s := newService(t)
	event := registration("ada@example.com")
	s.publishEvent(t, event)
	s.close(t)

	tests := map[string]string{
		"no header":   "",
		"not a token": "Bearer not-a-token",
		"expired":     "Bearer " + servicetest.Token(t, s.key, event.UserID, -time.Second),
		"wrong key":   "Bearer " + servicetest.Token(t, servicetest.NewKey(t), event.UserID, time.Hour),
	}
	for name, authorization := range tests {
		t.Run(name, func(t *testing.T) {
			got := s.get(t, "/profile", authorization)

			if got.Status != http.StatusUnauthorized || string(got.Data) != "null" {
				t.Errorf("response = %d %s, want 401", got.Status, got.Body)
			}
		})
	}
}
