-- name: ListCategories :many
SELECT id, name FROM categories ORDER BY id;

-- name: CreateProduct :one
INSERT INTO products(title, description, price_kopecks, category_id, seller_id)
VALUES ($1, $2, $3, $4, $5) RETURNING id;

-- name: UpdateProduct :execrows
UPDATE products SET title = $1, description = $2, price_kopecks = $3, category_id = $4
WHERE id = $5 AND seller_id = $6;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE id = $1 AND seller_id = $2;

-- name: ProductOwner :one
SELECT seller_id FROM products WHERE id = $1;

-- name: LockProduct :one
SELECT seller_id FROM products WHERE id = $1 FOR UPDATE;

-- name: ListProducts :many
SELECT sqlc.embed(p), c.name AS category_name,
       ARRAY(SELECT i.id FROM images i WHERE i.product_id = p.id ORDER BY i.id)::bigint[] AS image_ids,
       EXISTS (SELECT 1 FROM favorites f WHERE f.product_id = p.id AND f.user_id = sqlc.arg(viewer)::bigint) AS favorite
FROM products p
JOIN categories c ON c.id = p.category_id
WHERE (sqlc.arg(product_id)::bigint = 0 OR p.id = sqlc.arg(product_id))
  AND (sqlc.arg(seller)::bigint = 0 OR p.seller_id = sqlc.arg(seller))
  AND (sqlc.arg(category)::integer = 0 OR p.category_id = sqlc.arg(category))
  AND (sqlc.arg(pattern)::text = '' OR p.title ILIKE sqlc.arg(pattern) ESCAPE '!')
  AND p.price_kopecks BETWEEN sqlc.arg(min_price)::bigint AND sqlc.arg(max_price)::bigint
  AND (NOT sqlc.arg(only_favorites)::boolean OR EXISTS (
        SELECT 1 FROM favorites f WHERE f.product_id = p.id AND f.user_id = sqlc.arg(viewer)))
ORDER BY CASE WHEN sqlc.arg(ordering)::text = 'price_asc' THEN p.price_kopecks END ASC,
         CASE WHEN sqlc.arg(ordering) = 'price_desc' THEN p.price_kopecks END DESC,
         CASE WHEN sqlc.arg(ordering) = 'oldest' THEN p.created_at END ASC,
         CASE WHEN sqlc.arg(ordering) = 'oldest' THEN p.id END ASC,
         p.created_at DESC, p.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: AddFavorite :exec
INSERT INTO favorites(user_id, product_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveFavorite :exec
DELETE FROM favorites WHERE user_id = $1 AND product_id = $2;
