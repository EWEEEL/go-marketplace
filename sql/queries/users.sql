-- name: CreateUser :one
INSERT INTO users (email, password_hash) VALUES ($1, $2) RETURNING id, email;

-- name: FindUser :one
SELECT id, email, password_hash FROM users WHERE email = $1;

-- name: CurrentUser :one
SELECT id, email FROM users WHERE id = $1;
