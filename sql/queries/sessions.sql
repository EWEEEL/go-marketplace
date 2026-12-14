-- name: StartSession :one
INSERT INTO sessions(user_id, token_hash, expires_at)
VALUES ($1,$2,now() + interval '30 days') RETURNING id,expires_at;

-- name: RotateSession :one
UPDATE sessions SET token_hash = sqlc.arg(new_hash)
WHERE token_hash = sqlc.arg(old_hash) AND expires_at > now()
RETURNING id, user_id, expires_at;

-- name: ActiveSession :one
SELECT EXISTS(SELECT 1 FROM sessions WHERE id = $1 AND user_id = $2 AND expires_at > now())::boolean;

-- name: EndSession :exec
DELETE FROM sessions WHERE token_hash = $1;

-- name: RevokeSession :exec
DELETE FROM sessions WHERE id = $1 AND user_id = $2;

-- name: PurgeSessions :exec
DELETE FROM sessions WHERE expires_at <= now();
