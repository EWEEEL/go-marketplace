-- name: ClearAvatar :exec
DELETE FROM avatars WHERE user_id = $1;

-- name: CreateAvatar :one
INSERT INTO avatars(user_id,object_key,content_type,size_bytes)
VALUES ($1,$2,$3,$4) RETURNING id;

-- name: GetAvatar :one
SELECT object_key,content_type,size_bytes FROM avatars WHERE id=$1;

-- name: LockUser :one
SELECT id FROM users WHERE id=$1 FOR UPDATE;
