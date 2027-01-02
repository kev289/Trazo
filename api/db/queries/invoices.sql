-- Queries of the supplier invoices module (internal/invoices).

-- name: InsertInvoice :one
INSERT INTO purchase_invoices (
    org_id, site_id, number, cufe, issue_date, currency, supplier_nit, supplier_name, buyer_nit,
    subtotal, tax_total, total, file_name, file_content, created_by
) VALUES (
    @org_id, @site_id, @number, @cufe, @issue_date, @currency, @supplier_nit, @supplier_name, @buyer_nit,
    @subtotal, @tax_total, @total, @file_name, @file_content, @created_by
)
RETURNING id;

-- name: InsertInvoiceLine :exec
INSERT INTO purchase_invoice_lines (
    org_id, invoice_id, line_number, description, seller_code, standard_code,
    quantity, unit_code, unit_price, line_total, tax_amount, tax_percent, product_id, entry_quantity
) VALUES (
    @org_id, @invoice_id, @line_number, @description, @seller_code, @standard_code,
    @quantity, @unit_code, @unit_price, @line_total, @tax_amount, @tax_percent, @product_id, @entry_quantity
);

-- name: InvoiceByCUFE :one
SELECT id FROM purchase_invoices WHERE org_id = @org_id AND cufe = @cufe;

-- The product a line points to, tried in order: the barcode (the line's
-- standard code), the SKU (the supplier's code), and the product that the
-- same supplier's same code was matched to on an earlier invoice.
-- name: MatchInvoiceLine :one
SELECT id FROM (
    SELECT p.id, 1 AS rank, NULL::timestamptz AS seen_at FROM products p
    WHERE p.org_id = @org_id AND sqlc.narg('standard_code')::text IS NOT NULL AND p.barcode = sqlc.narg('standard_code')::text
    UNION ALL
    SELECT p.id, 2, NULL FROM products p
    WHERE p.org_id = @org_id AND sqlc.narg('seller_code')::text IS NOT NULL AND lower(p.sku) = lower(sqlc.narg('seller_code')::text)
    UNION ALL
    SELECT l.product_id, 3, i.created_at FROM purchase_invoice_lines l
    JOIN purchase_invoices i ON i.id = l.invoice_id
    WHERE l.org_id = @org_id AND l.product_id IS NOT NULL AND sqlc.narg('seller_code')::text IS NOT NULL
      AND l.seller_code = sqlc.narg('seller_code')::text AND i.supplier_nit = @supplier_nit
) m
-- The most recent choice wins when the supplier's code was matched differently.
ORDER BY rank, seen_at DESC NULLS LAST
LIMIT 1;

-- name: GetInvoice :one
SELECT i.id, i.site_id, s.name AS site_name, i.number, i.cufe, i.issue_date, i.currency,
       i.supplier_nit, i.supplier_name, i.buyer_nit, i.subtotal, i.tax_total, i.total,
       i.file_name, i.status, i.created_at, cu.name AS created_by_name, i.received_at, ru.name AS received_by_name
FROM purchase_invoices i
JOIN sites s ON s.org_id = i.org_id AND s.id = i.site_id
JOIN users cu ON cu.org_id = i.org_id AND cu.id = i.created_by
LEFT JOIN users ru ON ru.org_id = i.org_id AND ru.id = i.received_by
WHERE i.org_id = @org_id AND i.id = @id;

-- name: ListInvoiceLines :many
SELECT l.id, l.line_number, l.description, l.seller_code, l.standard_code, l.quantity, l.unit_code,
       l.unit_price, l.line_total, l.tax_amount, l.tax_percent, l.product_id, l.entry_quantity, l.movement_id,
       p.sku AS product_sku, p.name AS product_name, p.unit AS product_unit
FROM purchase_invoice_lines l
LEFT JOIN products p ON p.org_id = l.org_id AND p.id = l.product_id
WHERE l.org_id = @org_id AND l.invoice_id = @invoice_id
ORDER BY l.line_number;

-- name: ListInvoices :many
SELECT i.id, i.site_id, s.name AS site_name, i.number, i.supplier_nit, i.supplier_name, i.issue_date,
       i.total, i.currency, i.status, i.created_at,
       (SELECT count(*) FROM purchase_invoice_lines l WHERE l.invoice_id = i.id)::int AS line_count,
       (SELECT count(*) FROM purchase_invoice_lines l WHERE l.invoice_id = i.id AND l.product_id IS NOT NULL)::int AS matched_count
FROM purchase_invoices i
JOIN sites s ON s.org_id = i.org_id AND s.id = i.site_id
WHERE i.org_id = @org_id
ORDER BY i.created_at DESC, i.id
LIMIT @row_limit;

-- name: InvoiceFile :one
SELECT file_name, file_content FROM purchase_invoices WHERE org_id = @org_id AND id = @id;

-- name: LockInvoice :one
SELECT status, site_id, number, supplier_name FROM purchase_invoices WHERE org_id = @org_id AND id = @id FOR UPDATE;

-- name: SetInvoiceLine :one
UPDATE purchase_invoice_lines SET product_id = @product_id, entry_quantity = @entry_quantity
WHERE org_id = @org_id AND invoice_id = @invoice_id AND id = @id
RETURNING id;

-- name: ProductExists :one
SELECT EXISTS (SELECT 1 FROM products WHERE org_id = @org_id AND id = @id);

-- name: InvoiceLinesToReceive :many
SELECT id, product_id, entry_quantity FROM purchase_invoice_lines
WHERE org_id = @org_id AND invoice_id = @invoice_id AND product_id IS NOT NULL AND entry_quantity > 0
ORDER BY line_number;

-- name: SetInvoiceLineMovement :exec
UPDATE purchase_invoice_lines SET movement_id = @movement_id WHERE org_id = @org_id AND id = @id;

-- name: MarkInvoiceReceived :exec
UPDATE purchase_invoices SET status = 'received', received_by = @received_by, received_at = now()
WHERE org_id = @org_id AND id = @id AND status = 'draft';

-- A draft can be thrown away (a wrong file, the wrong site).
-- name: DeleteInvoiceLines :exec
DELETE FROM purchase_invoice_lines WHERE org_id = @org_id AND invoice_id = @invoice_id;

-- name: DeleteInvoice :exec
DELETE FROM purchase_invoices WHERE org_id = @org_id AND id = @id AND status = 'draft';
