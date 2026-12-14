-- +goose Up
ALTER TABLE users ADD COLUMN username text,
    ADD COLUMN city text NOT NULL DEFAULT '' CHECK (char_length(city) <= 64),
    ADD COLUMN bio text NOT NULL DEFAULT '' CHECK (char_length(bio) <= 500),
    ADD COLUMN telegram text NOT NULL DEFAULT '' CHECK (char_length(telegram) <= 32);
UPDATE users SET username = CASE WHEN email = 'demo@example.invalid' AND password_hash = 'disabled'
    THEN 'Команда LABS' ELSE 'Продавец ' || id END;
ALTER TABLE users ALTER COLUMN username SET NOT NULL,
    ADD CONSTRAINT username_length CHECK (char_length(btrim(username)) BETWEEN 2 AND 40);
CREATE UNIQUE INDEX users_username_ci ON users (lower(username));

CREATE TABLE sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    token_hash bytea NOT NULL UNIQUE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_expiry ON sessions(expires_at);
CREATE INDEX sessions_user ON sessions(user_id);

CREATE TABLE avatars (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id bigint NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
    object_key text NOT NULL UNIQUE,
    content_type text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0)
);
CREATE TRIGGER avatar_deleted AFTER DELETE ON avatars
    FOR EACH ROW EXECUTE FUNCTION enqueue_image_delete();

ALTER TABLE products ADD COLUMN updated_at timestamptz;
UPDATE products SET updated_at = created_at;
ALTER TABLE products ALTER COLUMN updated_at SET DEFAULT now(), ALTER COLUMN updated_at SET NOT NULL;
CREATE INDEX products_title_fts ON products USING gin (to_tsvector('russian', title));

-- +goose Down
DROP INDEX products_title_fts;
ALTER TABLE products DROP COLUMN updated_at;
DROP TABLE avatars, sessions;
ALTER TABLE users DROP COLUMN username, DROP COLUMN city, DROP COLUMN bio, DROP COLUMN telegram;
