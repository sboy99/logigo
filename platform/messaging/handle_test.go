package messaging_test

import (
	"context"
	"strings"
	"testing"

	"github.com/sboy99/logigo/platform/messaging"
)

type named struct {
	Name string `json:"name"`
}

func TestVersionedHandsOverAnEventOfItsVersionWithADeadline(t *testing.T) {
	var got named
	var bounded bool
	handle := messaging.Versioned(2, func(ctx context.Context, event named) error {
		_, bounded = ctx.Deadline()
		got = event
		return nil
	})

	err := handle(context.Background(), []byte(`{"version":2,"name":"ada"}`))

	if err != nil || got.Name != "ada" || !bounded {
		t.Errorf("handled %+v with a deadline %t, %v, want ada with one", got, bounded, err)
	}
}

func TestVersionedRefusesWhatItCannotRead(t *testing.T) {
	tests := map[string]struct{ payload, want string }{
		"not JSON":             {`nonsense`, "unreadable payload"},
		"another version":      {`{"version":3,"name":7}`, "unsupported version 3"},
		"a field of no string": {`{"version":2,"name":7}`, "unreadable payload"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			handle := messaging.Versioned(2, func(context.Context, named) error {
				t.Error("the event was handed over")
				return nil
			})

			err := handle(context.Background(), []byte(test.payload))

			if err == nil || !strings.Contains(err.Error(), test.want) {
				t.Errorf("handle = %v, want %q", err, test.want)
			}
		})
	}
}
