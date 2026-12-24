-- name: CreateAddress :exec
INSERT INTO addresses (id, user_id, label, line1, line2, city, postal_code, country_code)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8);

-- name: ListAddresses :many
SELECT id, label, line1, line2, city, postal_code, country_code
FROM addresses
WHERE user_id = $1
ORDER BY created_at, id;

-- name: FindAddress :one
SELECT id, label, line1, line2, city, postal_code, country_code
FROM addresses
WHERE id = $1 AND user_id = $2;

-- name: UpdateAddress :execrows
UPDATE addresses
SET label = $3, line1 = $4, line2 = $5, city = $6, postal_code = $7, country_code = $8
WHERE id = $1 AND user_id = $2;

-- name: DeleteAddress :execrows
DELETE FROM addresses
WHERE id = $1 AND user_id = $2;

-- The lock lasts until the transaction ends, so two that add an address for one
-- user take turns.
-- name: LockProfile :one
SELECT user_id
FROM profiles
WHERE user_id = $1
FOR NO KEY UPDATE;

-- name: CountAddresses :one
SELECT count(*)
FROM addresses
WHERE user_id = $1;
