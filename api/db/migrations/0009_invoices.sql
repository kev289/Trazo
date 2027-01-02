-- Supplier invoices (roadmap step 2): the DIAN electronic invoice behind a
-- purchase, read line by line, with each stock entry linked to its line.
--
-- 1. purchase_invoices: one per invoice, with the original file kept as it
--    came (the .zip or .xml), so the purchase can always be traced back to
--    the document. The CUFE is unique per organization: the same invoice is
--    never entered twice. "draft" while its lines are matched to products,
--    "received" once its entries were recorded.
--
-- 2. purchase_invoice_lines: every line as the invoice says it (quantity,
--    unit price, VAT, the supplier's codes), the product it was matched to,
--    how many units of that product entered (a box of 100 screws is 100
--    units), and the movement it created.

-- +goose Up
CREATE TABLE purchase_invoices (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id        uuid NOT NULL REFERENCES organizations (id),
    site_id       uuid NOT NULL,
    number        text NOT NULL,
    cufe          text NOT NULL,
    issue_date    date,
    currency      text NOT NULL DEFAULT 'COP',
    supplier_nit  text NOT NULL,
    supplier_name text NOT NULL,
    buyer_nit     text,
    subtotal      numeric NOT NULL,
    tax_total     numeric NOT NULL,
    total         numeric NOT NULL,
    file_name     text NOT NULL,
    file_content  bytea NOT NULL,
    status        text NOT NULL DEFAULT 'draft' CHECK (status IN ('draft', 'received')),
    created_by    uuid NOT NULL,
    created_at    timestamptz NOT NULL DEFAULT now(),
    received_by   uuid,
    received_at   timestamptz,
    FOREIGN KEY (org_id, site_id) REFERENCES sites (org_id, id),
    FOREIGN KEY (org_id, created_by) REFERENCES users (org_id, id),
    FOREIGN KEY (org_id, received_by) REFERENCES users (org_id, id),
    UNIQUE (org_id, id),
    CONSTRAINT purchase_invoices_one_per_cufe UNIQUE (org_id, cufe),
    CONSTRAINT purchase_invoices_received_pair CHECK (
        (status = 'received') = (received_at IS NOT NULL) AND (received_at IS NULL) = (received_by IS NULL)
    )
);

CREATE INDEX purchase_invoices_org_date ON purchase_invoices (org_id, created_at DESC);

CREATE TABLE purchase_invoice_lines (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    org_id         uuid NOT NULL REFERENCES organizations (id),
    invoice_id     uuid NOT NULL,
    line_number    int NOT NULL,
    description    text NOT NULL,
    seller_code    text,
    standard_code  text,
    quantity       numeric NOT NULL,
    unit_code      text,
    unit_price     numeric NOT NULL,
    line_total     numeric NOT NULL,
    tax_amount     numeric NOT NULL,
    tax_percent    numeric NOT NULL,
    product_id     uuid,
    entry_quantity numeric CHECK (entry_quantity >= 0),
    movement_id    uuid REFERENCES movements (id),
    FOREIGN KEY (org_id, invoice_id) REFERENCES purchase_invoices (org_id, id),
    FOREIGN KEY (org_id, product_id) REFERENCES products (org_id, id),
    UNIQUE (invoice_id, line_number)
);

CREATE INDEX purchase_invoice_lines_invoice ON purchase_invoice_lines (invoice_id);
-- To match a new invoice's line with what was matched before for the same
-- supplier and code.
CREATE INDEX purchase_invoice_lines_code ON purchase_invoice_lines (org_id, seller_code) WHERE product_id IS NOT NULL;

-- +goose Down
DROP TABLE IF EXISTS purchase_invoice_lines;
DROP TABLE IF EXISTS purchase_invoices;
