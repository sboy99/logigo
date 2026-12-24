-- name: CreateProfile :exec
INSERT INTO profiles (user_id, email)
VALUES ($1, $2)
ON CONFLICT (user_id) DO NOTHING;

-- name: FindProfile :one
SELECT user_id, email, created_at
FROM profiles
WHERE user_id = $1;
