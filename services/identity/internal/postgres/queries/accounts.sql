-- name: CreateAccount :exec
INSERT INTO accounts (id, email, password_hash)
VALUES ($1, $2, $3);

-- name: FindAccountByEmail :one
SELECT id, email, password_hash
FROM accounts
WHERE email = $1;

-- name: FindAccountByID :one
SELECT id, email, password_hash
FROM accounts
WHERE id = $1;
