-- +goose Up
CREATE TABLE orders (
    id          uuid   PRIMARY KEY,
    -- The account's id in Identity.
    customer_id uuid   NOT NULL,
    status      text   NOT NULL,

    -- Both addresses are copies of what they were when the order was booked.
    pickup_line1         text NOT NULL,
    pickup_line2         text NOT NULL,
    pickup_city          text NOT NULL,
    pickup_postal_code   text NOT NULL,
    pickup_country_code  text NOT NULL,
    dropoff_line1        text NOT NULL,
    dropoff_line2        text NOT NULL,
    dropoff_city         text NOT NULL,
    dropoff_postal_code  text NOT NULL,
    dropoff_country_code text NOT NULL,

    -- In the smallest unit of the currency.
    amount     bigint      NOT NULL,
    currency   text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE orders;
