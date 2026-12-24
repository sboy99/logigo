-- name: CreateAccount :exec
INSERT INTO accounts (id, email, password_hash)
VALUES ($1, $2, $3);
