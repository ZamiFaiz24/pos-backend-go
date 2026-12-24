CREATE TABLE sale_items (
    id                  BIGSERIAL PRIMARY KEY,
    sale_id             BIGINT      NOT NULL REFERENCES sales(id) ON DELETE CASCADE,
    product_id          BIGINT      NOT NULL REFERENCES products(id) ON DELETE RESTRICT,
    quantity            INTEGER     NOT NULL CHECK (quantity > 0),
    price_at_sale_cents BIGINT      NOT NULL CHECK (price_at_sale_cents >= 0),
    subtotal_cents      BIGINT      NOT NULL CHECK (subtotal_cents >= 0),
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_sale_items_sale_id ON sale_items(sale_id);
CREATE INDEX idx_sale_items_product_id ON sale_items(product_id);
