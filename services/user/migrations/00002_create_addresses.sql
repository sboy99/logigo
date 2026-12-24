-- +goose Up
CREATE TABLE addresses (
    id           uuid        PRIMARY KEY,
    user_id      uuid        NOT NULL REFERENCES profiles (user_id),
    label        text        NOT NULL,
    line1        text        NOT NULL,
    line2        text        NOT NULL,
    city         text        NOT NULL,
    postal_code  text        NOT NULL,
    country_code text        NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now()
);

-- Every query for addresses is for one user's.
CREATE INDEX addresses_user_id_idx ON addresses (user_id);

-- +goose Down
DROP TABLE addresses;
