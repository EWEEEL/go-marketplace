-- name: ListCategories :many
SELECT id, name FROM categories ORDER BY id;

-- name: CreateProduct :one
INSERT INTO products(title, description, price_kopecks, category_id, seller_id)
VALUES ($1, $2, $3, $4, $5) RETURNING id;

-- name: UpdateProduct :execrows
UPDATE products SET updated_at = now(), title = $1, description = $2, price_kopecks = $3, category_id = $4
WHERE id = $5 AND seller_id = $6;

-- name: DeleteProduct :execrows
DELETE FROM products WHERE id = $1 AND seller_id = $2;

-- name: ProductOwner :one
SELECT seller_id FROM products WHERE id = $1;

-- name: LockProduct :one
SELECT seller_id FROM products WHERE id = $1 FOR UPDATE;

-- name: ListProducts :many
SELECT sqlc.embed(p), c.name AS category_name, u.username AS seller_name,
       COALESCE(a.id,0)::bigint AS avatar_id,
       ARRAY(SELECT i.id FROM images i WHERE i.product_id = p.id ORDER BY i.id)::bigint[] AS image_ids,
       EXISTS (SELECT 1 FROM favorites f WHERE f.product_id = p.id AND f.user_id = sqlc.arg(viewer)::bigint) AS favorite
FROM products p
JOIN users u ON u.id = p.seller_id
LEFT JOIN avatars a ON a.user_id = u.id
JOIN categories c ON c.id = p.category_id
WHERE (sqlc.arg(product_id)::bigint = 0 OR p.id = sqlc.arg(product_id))
  AND (sqlc.arg(seller)::bigint = 0 OR p.seller_id = sqlc.arg(seller))
  AND (sqlc.arg(category)::integer = 0 OR p.category_id = sqlc.arg(category))
  AND (
      sqlc.arg(term)::text = ''
      OR (p.title ILIKE sqlc.arg(needle)::text AND p.title ILIKE ALL (sqlc.arg(patterns)::text[]))
      OR (sqlc.arg(term) !~ '[%_!]' AND to_tsvector('russian', p.title) @@ plainto_tsquery('russian', sqlc.arg(term)))
  )
  AND p.price_kopecks BETWEEN sqlc.arg(min_price)::bigint AND sqlc.arg(max_price)::bigint
  AND (NOT sqlc.arg(only_favorites)::boolean OR EXISTS (
        SELECT 1 FROM favorites f WHERE f.product_id = p.id AND f.user_id = sqlc.arg(viewer)))
ORDER BY CASE WHEN sqlc.arg(ordering)::text = 'price_asc' THEN p.price_kopecks END ASC,
         CASE WHEN sqlc.arg(ordering) = 'price_desc' THEN p.price_kopecks END DESC,
         CASE WHEN sqlc.arg(ordering) = 'oldest' THEN p.created_at END ASC,
         CASE WHEN sqlc.arg(ordering) = 'oldest' THEN p.id END ASC,
         CASE WHEN sqlc.arg(ordering) = 'relevance' THEN
            CASE WHEN lower(p.title) = lower(sqlc.arg(term)) THEN 3
                 WHEN strpos(lower(p.title), lower(sqlc.arg(term))) > 0 THEN 2
                 ELSE 1 END END DESC,
         CASE WHEN sqlc.arg(ordering) = 'relevance'
              THEN ts_rank_cd(to_tsvector('russian',p.title),plainto_tsquery('russian',sqlc.arg(term))) END DESC,
         p.created_at DESC, p.id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;

-- name: AddFavorite :exec
INSERT INTO favorites(user_id, product_id) VALUES ($1, $2) ON CONFLICT DO NOTHING;

-- name: RemoveFavorite :exec
DELETE FROM favorites WHERE user_id = $1 AND product_id = $2;
