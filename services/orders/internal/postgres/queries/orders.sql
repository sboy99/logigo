-- name: CreateOrder :one
INSERT INTO orders (
    id, customer_id, status,
    pickup_line1, pickup_line2, pickup_city, pickup_postal_code, pickup_country_code,
    dropoff_line1, dropoff_line2, dropoff_city, dropoff_postal_code, dropoff_country_code,
    amount, currency, idempotency_key, pickup_address_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17)
RETURNING created_at;

-- name: FindOrder :one
SELECT *
FROM orders
WHERE id = $1 AND customer_id = $2;

-- Locks the order until the transaction ends, so that events for it are applied
-- one after the other.
-- name: LockOrderStatus :one
SELECT status
FROM orders
WHERE id = $1
FOR UPDATE;

-- name: SetOrderStatus :one
UPDATE orders
SET status = $2
WHERE id = $1
RETURNING *;

-- name: HasStatusChange :one
SELECT EXISTS (
    SELECT 1
    FROM status_changes
    WHERE order_id = $1 AND event_type = $2
);

-- name: AddStatusChange :exec
INSERT INTO status_changes (order_id, event_type)
VALUES ($1, $2);

-- name: FindOrderByKey :one
SELECT *
FROM orders
WHERE customer_id = $1 AND idempotency_key = $2;
