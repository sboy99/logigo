-- +goose Up
CREATE TABLE profiles (
    -- The account's id in Identity. As the key it alone makes sure a
    -- registration delivered twice gives one profile.
    user_id    uuid        PRIMARY KEY,
    email      text        NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE profiles;
