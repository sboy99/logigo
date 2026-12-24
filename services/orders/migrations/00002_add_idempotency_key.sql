-- +goose Up
-- The key a booking was sent with, and the one part of the request the order did
-- not already keep, to tell a repeat from a different request.
ALTER TABLE orders
    ADD COLUMN idempotency_key   text,
    ADD COLUMN pickup_address_id uuid;

-- Orders booked before this were sent without a key, and no request can repeat
-- them: they get their own id as one, and no pickup address.
UPDATE orders
SET idempotency_key = id::text, pickup_address_id = '00000000-0000-0000-0000-000000000000';

ALTER TABLE orders
    ALTER COLUMN idempotency_key SET NOT NULL,
    ALTER COLUMN pickup_address_id SET NOT NULL,
    -- Decides which of two bookings sent at once makes the order.
    ADD CONSTRAINT orders_customer_id_idempotency_key_key UNIQUE (customer_id, idempotency_key);

-- +goose Down
ALTER TABLE orders
    DROP COLUMN idempotency_key,
    DROP COLUMN pickup_address_id;
