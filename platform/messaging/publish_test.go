package messaging_test

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"

	"github.com/sboy99/logigo/platform/messaging"
	"github.com/sboy99/logigo/platform/servicetest"
)

// publisherFunc is a fake Publisher.
type publisherFunc func(topic, eventID string, payload []byte) error

func (f publisherFunc) Publish(_ context.Context, topic, eventID string, payload []byte) error {
	return f(topic, eventID, payload)
}

func TestPublishJSONPublishesTheEventEncoded(t *testing.T) {
	logger, logs := servicetest.NewLogger()
	var sent string
	publisher := publisherFunc(func(topic, eventID string, payload []byte) error {
		sent = topic + " " + eventID + " " + string(payload)
		return nil
	})

	messaging.PublishJSON(context.Background(), publisher, logger, "name.given", "e1",
		named{Name: "ada"}, slog.String("name_id", "n1"))

	if want := `name.given e1 {"name":"ada"}`; sent != want || logs.String() != "" {
		t.Errorf("sent %q and logged %q, want %q and nothing", sent, logs.String(), want)
	}
}

func TestPublishJSONLogsAnEventThatIsLost(t *testing.T) {
	refusing := publisherFunc(func(string, string, []byte) error { return errors.New("bus closed") })
	for name, test := range map[string]struct {
		event any
		cause string
	}{
		"refused by the bus": {named{}, "bus closed"},
		"not encodable":      {make(chan int), "encode: "},
	} {
		t.Run(name, func(t *testing.T) {
			logger, logs := servicetest.NewLogger()

			messaging.PublishJSON(context.Background(), refusing, logger, "name.given", "e1",
				test.event, slog.String("name_id", "n1"))

			for _, want := range []string{"name.given not published", `"name_id":"n1"`, test.cause} {
				if !strings.Contains(logs.String(), want) {
					t.Errorf("logged %s, want %s", logs.String(), want)
				}
			}
		})
	}
}
