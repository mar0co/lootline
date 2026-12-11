-- Main API: the product catalog, sellers, their offers and the keys they sell.

-- pg_trgm splits text into 3-letter chunks ("wit", "itc", "tch"...). Comparing
-- chunks lets search match typos ("witcher" vs "wticher") and partial names.
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE TABLE products (
    id           bigserial PRIMARY KEY,
    slug         text        NOT NULL UNIQUE,           -- URL id: /product/the-witcher-3
    name         text        NOT NULL,
    description  text        NOT NULL DEFAULT '',
    cover_url    text,                                  -- portrait cover (store cards)
    hero_url     text,                                  -- wide artwork (product page header)
    igdb_id      bigint      UNIQUE,                    -- where the data came from
    genres       text[]      NOT NULL DEFAULT '{}',
    release_date date,
    rating       numeric(5,2),                          -- IGDB score 0-100
    rating_count integer     NOT NULL DEFAULT 0,        -- how many ratings: our "popularity"
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- GIN trigram index: keeps typo-tolerant and partial-name search fast.
CREATE INDEX products_name_trgm ON products USING gin (name gin_trgm_ops);
CREATE INDEX products_popularity ON products (rating_count DESC);

CREATE TABLE sellers (
    id         bigserial PRIMARY KEY,
    name       text         NOT NULL UNIQUE,
    rating     numeric(3,2) NOT NULL CHECK (rating BETWEEN 0 AND 5),
    created_at timestamptz  NOT NULL DEFAULT now()
);

-- One seller selling one product for one platform and region at one price.
-- A product page lists all offers so the buyer can compare sellers.
CREATE TABLE offers (
    id          bigserial PRIMARY KEY,
    product_id  bigint  NOT NULL REFERENCES products (id) ON DELETE CASCADE,
    seller_id   bigint  NOT NULL REFERENCES sellers (id),
    platform    text    NOT NULL CHECK (platform IN ('steam', 'xbox', 'playstation', 'nintendo', 'ea-app', 'ubisoft', 'gog', 'epic')),
    region      text    NOT NULL CHECK (region IN ('global', 'europe', 'north-america', 'united-kingdom')),
    -- Money is stored as whole cents in an integer: floats cannot represent
    -- 0.10 exactly, and rounding errors in prices are not acceptable.
    price_cents integer NOT NULL CHECK (price_cents > 0),
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (product_id, seller_id, platform, region)
);
CREATE INDEX offers_product ON offers (product_id);
CREATE INDEX offers_platform_region ON offers (platform, region);

-- The digital keys behind each offer. A key is sold exactly once: checkout
-- moves it available -> reserved (during payment) -> sold.
CREATE TABLE product_keys (
    id              bigserial PRIMARY KEY,
    offer_id        bigint      NOT NULL REFERENCES offers (id) ON DELETE CASCADE,
    code_ciphertext bytea       NOT NULL,          -- encrypted at rest (AES-GCM), never plain text
    status          text        NOT NULL DEFAULT 'available' CHECK (status IN ('available', 'reserved', 'sold')),
    reserved_until  timestamptz,
    created_at      timestamptz NOT NULL DEFAULT now()
);
-- Partial index: finding "an available key for offer X" only scans available keys.
CREATE INDEX product_keys_available ON product_keys (offer_id) WHERE status = 'available';
