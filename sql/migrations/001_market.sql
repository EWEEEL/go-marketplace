-- +goose Up
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE users (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    email text NOT NULL UNIQUE CHECK (email = lower(email)),
    password_hash text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE categories (
    id integer GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    name text NOT NULL UNIQUE
);
INSERT INTO categories(name) VALUES
    ('Электроника'), ('Дом и сад'), ('Одежда и обувь'),
    ('Спорт'), ('Хобби'), ('Транспорт'), ('Другое');

CREATE TABLE products (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title text NOT NULL CHECK (char_length(btrim(title)) BETWEEN 1 AND 120),
    description text NOT NULL CHECK (char_length(btrim(description)) BETWEEN 1 AND 4000),
    price_kopecks bigint NOT NULL CHECK (price_kopecks BETWEEN 1 AND 99999999999),
    seller_id bigint NOT NULL REFERENCES users(id),
    category_id integer NOT NULL REFERENCES categories(id),
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX products_search ON products USING gin (title gin_trgm_ops);
CREATE INDEX products_category_price ON products(category_id, price_kopecks);
CREATE INDEX products_price ON products(price_kopecks, id);
CREATE INDEX products_recent ON products(created_at DESC, id DESC);
CREATE INDEX products_seller ON products(seller_id, created_at DESC, id DESC);

CREATE TABLE images (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    object_key text NOT NULL UNIQUE,
    content_type text NOT NULL,
    size_bytes bigint NOT NULL CHECK (size_bytes > 0)
);
CREATE INDEX images_product ON images(product_id, id);

CREATE TABLE favorites (
    user_id bigint NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    product_id bigint NOT NULL REFERENCES products(id) ON DELETE CASCADE,
    PRIMARY KEY (user_id, product_id)
);
CREATE INDEX favorites_product ON favorites(product_id);

-- A row survives a failed S3 request or a crash after the SQL transaction commits.
CREATE TABLE object_cleanup (
    object_key text PRIMARY KEY,
    due_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX object_cleanup_due ON object_cleanup(due_at);

-- +goose StatementBegin
CREATE FUNCTION enqueue_image_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO object_cleanup(object_key) VALUES (OLD.object_key);
    RETURN OLD;
END;
$$;
-- +goose StatementEnd
CREATE TRIGGER image_deleted AFTER DELETE ON images
    FOR EACH ROW EXECUTE FUNCTION enqueue_image_delete();

-- +goose Down
DROP TABLE favorites, images, object_cleanup, products, categories, users;
DROP FUNCTION enqueue_image_delete();
