-- +goose Up
-- The events that have moved each order, so that one arriving again is known.
CREATE TABLE status_changes (
    order_id   uuid        NOT NULL REFERENCES orders (id),
    event_type text        NOT NULL,
    applied_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (order_id, event_type)
);

-- +goose Down
DROP TABLE status_changes;
