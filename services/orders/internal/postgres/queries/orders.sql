-- name: CreateOrder :one
INSERT INTO orders (
    id, customer_id, status,
    pickup_line1, pickup_line2, pickup_city, pickup_postal_code, pickup_country_code,
    dropoff_line1, dropoff_line2, dropoff_city, dropoff_postal_code, dropoff_country_code,
    amount, currency
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING created_at;

-- name: FindOrder :one
SELECT *
FROM orders
WHERE id = $1 AND customer_id = $2;
