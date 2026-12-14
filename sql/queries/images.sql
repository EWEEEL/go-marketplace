-- name: CountImages :one
SELECT count(*) FROM images WHERE product_id = $1;

-- name: CreateImage :one
INSERT INTO images(product_id, object_key, content_type, size_bytes)
VALUES ($1, $2, $3, $4) RETURNING id;

-- name: GetImage :one
SELECT * FROM images WHERE id = $1;

-- name: DeleteImage :execrows
DELETE FROM images i USING products p
WHERE i.product_id = p.id AND p.seller_id = sqlc.arg(seller_id) AND p.id = sqlc.arg(product_id) AND i.id = sqlc.arg(image_id);

-- name: ReserveObject :exec
INSERT INTO object_cleanup(object_key, due_at) VALUES ($1, now() + interval '1 hour');

-- name: PendingObjects :many
SELECT object_key FROM object_cleanup WHERE due_at <= now() ORDER BY due_at LIMIT 32;

-- name: ClearObject :execrows
DELETE FROM object_cleanup WHERE object_key = $1;

-- name: RetryObject :exec
UPDATE object_cleanup SET due_at = now() + interval '1 minute' WHERE object_key = $1;
