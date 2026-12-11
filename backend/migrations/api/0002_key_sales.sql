-- When a key was sold. "Best sellers" on the homepage is computed from this:
-- real sales in the last 30 days, not a hand-picked list.
ALTER TABLE product_keys ADD COLUMN sold_at timestamptz;

CREATE INDEX product_keys_recent_sales ON product_keys (offer_id, sold_at) WHERE status = 'sold';
