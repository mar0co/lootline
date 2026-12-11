-- Accounts, sessions, orders and payments.

CREATE TABLE users (
    id            bigserial   PRIMARY KEY,
    email         text        NOT NULL CHECK (length(email) <= 254),
    password_hash text        NOT NULL, -- argon2id, see internal/platform/password
    created_at    timestamptz NOT NULL DEFAULT now()
);
-- One account per address, however it is capitalised.
CREATE UNIQUE INDEX users_email_unique ON users (lower(email));

-- Server-side sessions. The browser holds a random token in an httpOnly
-- cookie; we store only its SHA-256, so a leaked table cannot be used to log in.
CREATE TABLE sessions (
    token_hash bytea       PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    created_at timestamptz NOT NULL DEFAULT now(),
    expires_at timestamptz NOT NULL
);
CREATE INDEX sessions_user ON sessions (user_id);

-- An order is created "pending" with its prices locked and its keys reserved,
-- and becomes "paid" once the payment goes through. A pending order past
-- expires_at is treated as expired and its keys can be bought by others.
CREATE TABLE orders (
    id              bigserial   PRIMARY KEY,
    user_id         bigint      NOT NULL REFERENCES users (id),
    status          text        NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'paid', 'expired')),
    total_cents     integer     NOT NULL CHECK (total_cents > 0),
    -- Sent by the browser once per checkout attempt: a double-click or a
    -- retried request returns the same order instead of creating a second one.
    idempotency_key text        NOT NULL CHECK (length(idempotency_key) BETWEEN 8 AND 100),
    created_at      timestamptz NOT NULL DEFAULT now(),
    expires_at      timestamptz NOT NULL,
    paid_at         timestamptz,
    UNIQUE (user_id, idempotency_key),
    CHECK ((status = 'paid') = (paid_at IS NOT NULL))
);
CREATE INDEX orders_user ON orders (user_id, created_at DESC);

-- What was bought, at what price. Names are copied in (not joined later) so
-- order history stays correct even if the catalog changes.
CREATE TABLE order_items (
    id                   bigserial PRIMARY KEY,
    order_id             bigint    NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    offer_id             bigint    NOT NULL REFERENCES offers (id),
    product_slug         text      NOT NULL,
    product_name         text      NOT NULL,
    cover_url            text      NOT NULL DEFAULT '',
    seller_name          text      NOT NULL,
    platform             text      NOT NULL,
    region               text      NOT NULL,
    quantity             integer   NOT NULL CHECK (quantity BETWEEN 1 AND 10),
    unit_price_cents     integer   NOT NULL CHECK (unit_price_cents > 0), -- locked at order time
    original_price_cents integer   NOT NULL CHECK (original_price_cents >= unit_price_cents),
    discount_percent     integer   NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 90),
    deal_id              bigint,  -- the deal that was applied (owned by the deals service: no FK)
    deal_label           text
);
CREATE INDEX order_items_order ON order_items (order_id);

-- Every payment attempt, including declined and failed ones.
CREATE TABLE payments (
    id           bigserial   PRIMARY KEY,
    order_id     bigint      NOT NULL REFERENCES orders (id) ON DELETE CASCADE,
    status       text        NOT NULL CHECK (status IN ('approved', 'declined', 'error')),
    amount_cents integer     NOT NULL,
    reason       text,
    created_at   timestamptz NOT NULL DEFAULT now()
);
-- The database itself guarantees an order is never charged twice.
CREATE UNIQUE INDEX payments_one_approved ON payments (order_id) WHERE status = 'approved';

-- Which order item a key is reserved for or was sold to.
ALTER TABLE product_keys ADD COLUMN order_item_id bigint REFERENCES order_items (id);
CREATE INDEX product_keys_order_item ON product_keys (order_item_id) WHERE order_item_id IS NOT NULL;
ALTER TABLE product_keys ADD CONSTRAINT reserved_keys_belong_to_an_order
    CHECK (status <> 'reserved' OR (order_item_id IS NOT NULL AND reserved_until IS NOT NULL));
