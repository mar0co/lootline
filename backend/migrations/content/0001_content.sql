-- Content service: banners and the homepage layout.

CREATE TABLE banners (
    id         bigserial PRIMARY KEY,
    title      text        NOT NULL,
    subtitle   text        NOT NULL DEFAULT '',
    image_url  text        NOT NULL,
    link_url   text        NOT NULL,
    cta_label  text        NOT NULL DEFAULT 'Shop now',
    position   integer     NOT NULL DEFAULT 0,
    starts_at  timestamptz,                         -- NULL = no start limit
    ends_at    timestamptz,                         -- NULL = no end limit
    active     boolean     NOT NULL DEFAULT true,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- The homepage is data: each row is one block, in display order. Changing the
-- homepage means changing rows here; the frontend just renders what it gets.
CREATE TABLE homepage_blocks (
    id         bigserial PRIMARY KEY,
    position   integer NOT NULL,
    block_type text    NOT NULL CHECK (block_type IN ('banner_carousel', 'deals', 'best_sellers', 'product_rail')),
    title      text    NOT NULL DEFAULT '',
    config     jsonb   NOT NULL DEFAULT '{}',       -- block-specific settings, e.g. {"limit": 8}
    enabled    boolean NOT NULL DEFAULT true
);
