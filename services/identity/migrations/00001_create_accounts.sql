-- +goose Up
CREATE TABLE accounts (
    id            uuid        PRIMARY KEY,
    -- Stored trimmed and lowercased. This constraint alone decides whether an
    -- email is taken.
    email         text        NOT NULL CONSTRAINT accounts_email_key UNIQUE,
    password_hash text        NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE accounts;
