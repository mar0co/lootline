-- Deals service: time-limited discounts on offers.

CREATE TABLE deals (
    id               bigserial PRIMARY KEY,
    -- offer_id points at offers.id in the MAIN API's database. There is no
    -- foreign key: each service owns its own database, and services refer to
    -- each other's data only by id, through their APIs.
    offer_id         bigint      NOT NULL,
    discount_percent integer     NOT NULL CHECK (discount_percent BETWEEN 1 AND 90),
    label            text        NOT NULL DEFAULT '',
    starts_at        timestamptz NOT NULL,
    ends_at          timestamptz NOT NULL,
    created_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (ends_at > starts_at)
);
CREATE INDEX deals_offer_window ON deals (offer_id, starts_at, ends_at);
