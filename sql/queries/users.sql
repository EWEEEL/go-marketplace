-- name: CreateUser :one
INSERT INTO users (email, password_hash, username) VALUES ($1,$2,$3) RETURNING id, email;

-- name: FindUser :one
SELECT id, email, password_hash FROM users WHERE email = $1;

-- name: CurrentUser :one
SELECT id, email FROM users WHERE id = $1;

-- name: Seller :one
SELECT u.id, u.username, u.created_at, u.city, u.bio, u.telegram,
       COALESCE(a.id,0)::bigint AS avatar_id,
       (SELECT count(*) FROM products p WHERE p.seller_id=u.id)::bigint AS product_count
FROM users u LEFT JOIN avatars a ON a.user_id=u.id WHERE u.id=$1;

-- name: UpdateProfile :execrows
UPDATE users SET username=$1, city=$2, bio=$3, telegram=$4 WHERE id=$5;
