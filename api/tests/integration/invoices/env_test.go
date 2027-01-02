// Integration tests of the supplier invoices against a real Postgres:
// uploading a DIAN electronic invoice, matching its lines to products,
// entering them as movements linked to their line, and who may do what.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./tests/integration/invoices/
package invoices_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/invoices"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/tests/integration/testutil"
)

type testEnv struct {
	srv           *httptest.Server
	pool          *pgxpool.Pool
	orgID         uuid.UUID
	site          uuid.UUID
	screws, tape  uuid.UUID
	otherOrgScrew uuid.UUID
}

// Screws (barcode 7700000000017) and tape (sku CA-19) at Bodega Norte.
// Another org has a product with the same barcode, which must never match.
func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	pool := testutil.Connect(t)
	other := uuid.New()
	e := &testEnv{pool: pool, orgID: uuid.New(), site: uuid.New(), screws: uuid.New(), tape: uuid.New(), otherOrgScrew: uuid.New()}
	testutil.DeleteOrgsOnCleanup(t, pool, e.orgID, other)
	adminID, operatorID := uuid.New(), uuid.New()
	e.exec(t, `INSERT INTO organizations (id, name) VALUES ($1, 'Test org'), ($2, 'Other org')`, e.orgID, other)
	e.exec(t, `INSERT INTO sites (id, org_id, name) VALUES ($1, $2, 'Bodega Norte')`, e.site, e.orgID)
	e.exec(t, `INSERT INTO users (id, org_id, name, role, email, password_hash) VALUES ($1, $2, 'Ana', 'admin', $3, 'x')`, adminID, e.orgID, testutil.NewEmail())
	e.exec(t, `INSERT INTO users (id, org_id, site_id, name, role) VALUES ($1, $2, $3, 'Oscar', 'operator')`, operatorID, e.orgID, e.site)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit, barcode) VALUES
		($1, $3, 'TOR-M6', 'Tornillo M6', 'und', '7700000000017'),
		($2, $3, 'CA-19', 'Cinta aislante', 'und', NULL)`, e.screws, e.tape, e.orgID)
	e.exec(t, `INSERT INTO products (id, org_id, sku, name, unit, barcode) VALUES ($1, $2, 'X-1', 'Tornillo ajeno', 'und', '7700000000099')`, e.otherOrgScrew, other)

	mux := http.NewServeMux()
	invoices.NewHandler(invoices.NewService(invoices.NewRepo(pool))).Register(mux)
	movements.NewHandler(movements.NewService(movements.NewRepo(pool))).Register(mux)
	e.srv = testutil.ServeAs(t, mux, map[string]auth.Session{
		"admin":    {UserID: adminID, OrgID: e.orgID, Role: auth.RoleAdmin},
		"operator": {UserID: operatorID, OrgID: e.orgID, Role: auth.RoleOperator, SiteID: &e.site},
	})
	return e
}

func (e *testEnv) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	testutil.Exec(t, e.pool, sql, args...)
}

func (e *testEnv) request(t *testing.T, as, method, path string, body any) (int, map[string]any) {
	t.Helper()
	return testutil.RequestAs(t, e.srv.URL, as, method, path, body)
}

type line struct {
	desc, seller, standard string
	qty, total, tax        float64
}

// invoiceXML is a minimal DIAN invoice (fictitious supplier 900123456).
func invoiceXML(number, cufe string, lines ...line) []byte {
	var b strings.Builder
	var sub, tax float64
	for _, l := range lines {
		sub += l.total
		tax += l.tax
	}
	fmt.Fprintf(&b, `<?xml version="1.0" encoding="UTF-8"?>
<Invoice xmlns="urn:oasis:names:specification:ubl:schema:xsd:Invoice-2" xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2" xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
<cbc:ID>%s</cbc:ID><cbc:UUID>%s</cbc:UUID><cbc:IssueDate>2026-12-15</cbc:IssueDate><cbc:DocumentCurrencyCode>COP</cbc:DocumentCurrencyCode>
<cac:AccountingSupplierParty><cac:Party><cac:PartyTaxScheme><cbc:RegistrationName>Ferretería Demo</cbc:RegistrationName><cbc:CompanyID>900123456</cbc:CompanyID></cac:PartyTaxScheme></cac:Party></cac:AccountingSupplierParty>
<cac:TaxTotal><cbc:TaxAmount>%.2f</cbc:TaxAmount></cac:TaxTotal>
<cac:LegalMonetaryTotal><cbc:LineExtensionAmount>%.2f</cbc:LineExtensionAmount><cbc:PayableAmount>%.2f</cbc:PayableAmount></cac:LegalMonetaryTotal>`,
		number, cufe, tax, sub, sub+tax)
	for i, l := range lines {
		std := ""
		if l.standard != "" {
			std = "<cac:StandardItemIdentification><cbc:ID>" + l.standard + "</cbc:ID></cac:StandardItemIdentification>"
		}
		fmt.Fprintf(&b, `<cac:InvoiceLine><cbc:ID>%d</cbc:ID><cbc:InvoicedQuantity unitCode="94">%g</cbc:InvoicedQuantity><cbc:LineExtensionAmount>%.2f</cbc:LineExtensionAmount>
<cac:TaxTotal><cbc:TaxAmount>%.2f</cbc:TaxAmount><cac:TaxSubtotal><cac:TaxCategory><cbc:Percent>19</cbc:Percent><cac:TaxScheme><cbc:ID>01</cbc:ID></cac:TaxScheme></cac:TaxCategory></cac:TaxSubtotal></cac:TaxTotal>
<cac:Item><cbc:Description>%s</cbc:Description><cac:SellersItemIdentification><cbc:ID>%s</cbc:ID></cac:SellersItemIdentification>%s</cac:Item>
<cac:Price><cbc:PriceAmount>%.2f</cbc:PriceAmount></cac:Price></cac:InvoiceLine>`,
			i+1, l.qty, l.total, l.tax, l.desc, l.seller, std, l.total/l.qty)
	}
	b.WriteString("</Invoice>")
	return []byte(b.String())
}

// The usual invoice: 10 screws (matched by barcode), 2 rolls of tape
// (matched by sku) and freight (no product).
func usualInvoice(cufe string) []byte {
	return invoiceXML("FE-1001", cufe,
		line{desc: "Tornillo hexagonal M6", seller: "TH-M6-20", standard: "7700000000017", qty: 10, total: 15000, tax: 2850},
		line{desc: "Cinta aislante", seller: "ca-19", qty: 2, total: 5000, tax: 950},
		line{desc: "Flete", seller: "FLETE", qty: 1, total: 8000, tax: 0},
	)
}

func zipOf(t *testing.T, name string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	f, _ := w.Create(name)
	f.Write(data)
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func (e *testEnv) upload(t *testing.T, as, name string, data []byte, siteID uuid.UUID) (int, map[string]any) {
	t.Helper()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", name)
	part.Write(data)
	w.WriteField("site_id", siteID.String())
	w.Close()
	req, _ := http.NewRequest("POST", e.srv.URL+"/invoices", &body)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set(testutil.HeaderTestAs, as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (e *testEnv) uploadOK(t *testing.T, name string, data []byte) map[string]any {
	t.Helper()
	status, inv := e.upload(t, "admin", name, data, e.site)
	testutil.ExpectStatus(t, status, http.StatusCreated, inv)
	return inv
}

func (e *testEnv) download(t *testing.T, as, path string) (int, http.Header, []byte) {
	t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	req.Header.Set(testutil.HeaderTestAs, as)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, b
}

func (e *testEnv) stock(t *testing.T, product uuid.UUID) float64 {
	t.Helper()
	var q float64
	if err := e.pool.QueryRow(context.Background(),
		`SELECT coalesce((SELECT quantity FROM stock_levels WHERE product_id = $1 AND site_id = $2), 0)`, product, e.site).Scan(&q); err != nil {
		t.Fatal(err)
	}
	return q
}

func lines(inv map[string]any) []map[string]any {
	raw, _ := inv["lines"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, l := range raw {
		out = append(out, l.(map[string]any))
	}
	return out
}

func id(m map[string]any) string { return m["id"].(string) }
