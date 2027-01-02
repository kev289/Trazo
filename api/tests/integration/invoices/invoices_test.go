package invoices_test

import (
	"bytes"
	"context"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

func TestUploadReadsTheInvoiceAndMatchesLines(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "ad0900123456.zip", zipOf(t, "ad0900123456.xml", usualInvoice("cufe-a")))
	if inv["number"] != "FE-1001" || inv["cufe"] != "cufe-a" || inv["supplier_nit"] != "900123456" ||
		inv["status"] != "draft" || inv["total"] != 31800.0 || inv["tax_total"] != 3800.0 || inv["created_by_name"] != "Ana" {
		t.Fatalf("unexpected invoice: %v", inv)
	}
	ls := lines(inv)
	if len(ls) != 3 {
		t.Fatalf("lines: %v", ls)
	}
	if ls[0]["product_id"] != e.screws.String() || ls[0]["entry_quantity"] != 10.0 || ls[0]["unit_cost"] != 1500.0 || ls[0]["unit_tax"] != 285.0 {
		t.Fatalf("the screws match by barcode: %v", ls[0])
	}
	if ls[1]["product_id"] != e.tape.String() {
		t.Fatalf("the tape matches by sku, whatever the case: %v", ls[1])
	}
	if ls[2]["product_id"] != nil {
		t.Fatalf("the freight is no product: %v", ls[2])
	}

	status, list := e.request(t, "admin", "GET", "/invoices", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, list)
	items := list["invoices"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["matched_count"] != 2.0 || items[0].(map[string]any)["line_count"] != 3.0 {
		t.Fatalf("unexpected list: %v", list)
	}
}

func TestTheSameInvoiceIsUploadedOnce(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "f.xml", usualInvoice("cufe-dup"))
	status, body := e.upload(t, "admin", "f.xml", usualInvoice("cufe-dup"), e.site)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "invoice_exists")
	if body["details"].(map[string]any)["invoice_id"] != id(inv) {
		t.Fatalf("the conflict should point to the first upload: %v", body)
	}
}

func TestReceiveEntersTheLinesLinkedToTheInvoice(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "f.xml", usualInvoice("cufe-r"))
	ls := lines(inv)
	// Each roll of tape came as a box of 10: 20 units entered.
	status, inv := e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+id(ls[1]), map[string]any{"product_id": e.tape, "entry_quantity": 20})
	testutil.ExpectStatus(t, status, http.StatusOK, inv)
	if lines(inv)[1]["unit_cost"] != 250.0 {
		t.Fatalf("5000 over 20 units is 250 each: %v", lines(inv)[1])
	}

	status, inv = e.request(t, "admin", "POST", "/invoices/"+id(inv)+"/receive", nil)
	testutil.ExpectStatus(t, status, http.StatusOK, inv)
	if inv["status"] != "received" || inv["received_by_name"] != "Ana" {
		t.Fatalf("unexpected invoice: %v", inv)
	}
	if e.stock(t, e.screws) != 10 || e.stock(t, e.tape) != 20 {
		t.Fatalf("stocks: %v %v", e.stock(t, e.screws), e.stock(t, e.tape))
	}
	ls = lines(inv)
	if ls[0]["movement_id"] == nil || ls[1]["movement_id"] == nil || ls[2]["movement_id"] != nil {
		t.Fatalf("every entered line links its movement, the freight none: %v", ls)
	}
	var typ, note string
	if err := e.pool.QueryRow(context.Background(), `SELECT type, note FROM movements WHERE org_id = $1 AND id = $2`,
		e.orgID, ls[0]["movement_id"]).Scan(&typ, &note); err != nil {
		t.Fatal(err)
	}
	if typ != "in" || note != "FE-1001 · Ferretería Demo" {
		t.Fatalf("movement: %s %q", typ, note)
	}

	// A received invoice does not change, is not received twice and stays.
	status, body := e.request(t, "admin", "POST", "/invoices/"+id(inv)+"/receive", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "invoice_received")
	status, body = e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+id(ls[2]), map[string]any{"product_id": e.screws, "entry_quantity": 1})
	testutil.ExpectCode(t, body, "invoice_received")
	status, body = e.request(t, "admin", "DELETE", "/invoices/"+id(inv), nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	if e.stock(t, e.screws) != 10 {
		t.Fatal("receiving twice must not enter twice")
	}
}

func TestLaterInvoicesRememberTheMatch(t *testing.T) {
	e := newTestEnv(t)
	first := invoiceXML("FE-1", "cufe-1", line{desc: "Guaya 1/8", seller: "GY-18", qty: 5, total: 10000, tax: 1900})
	inv := e.uploadOK(t, "a.xml", first)
	if lines(inv)[0]["product_id"] != nil {
		t.Fatal("nothing in the catalog is GY-18 yet")
	}
	e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+id(lines(inv)[0]), map[string]any{"product_id": e.screws, "entry_quantity": 5})

	second := invoiceXML("FE-2", "cufe-2", line{desc: "Guaya 1/8", seller: "GY-18", qty: 3, total: 6000, tax: 1140})
	inv = e.uploadOK(t, "b.xml", second)
	if lines(inv)[0]["product_id"] != e.screws.String() {
		t.Fatalf("the supplier's code should match what was chosen before: %v", lines(inv)[0])
	}
}

func TestLinesNeedAProductToEnter(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "f.xml", invoiceXML("FE-9", "cufe-9", line{desc: "Flete", seller: "FLETE", qty: 1, total: 8000}))
	status, body := e.request(t, "admin", "POST", "/invoices/"+id(inv)+"/receive", nil)
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "invoice_nothing_to_enter")

	l := id(lines(inv)[0])
	status, body = e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+l, map[string]any{"product_id": e.otherOrgScrew, "entry_quantity": 1})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "product_not_found")
	status, body = e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+l, map[string]any{"product_id": e.screws, "entry_quantity": -1})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "invalid_input")
	status, body = e.request(t, "admin", "PUT", "/invoices/"+id(inv)+"/lines/"+uuid.NewString(), map[string]any{"product_id": e.screws, "entry_quantity": 1})
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
}

func TestDraftsCanBeDeleted(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "f.xml", usualInvoice("cufe-del"))
	status, body := e.request(t, "admin", "DELETE", "/invoices/"+id(inv), nil)
	testutil.ExpectStatus(t, status, http.StatusNoContent, body)
	status, body = e.request(t, "admin", "GET", "/invoices/"+id(inv), nil)
	testutil.ExpectStatus(t, status, http.StatusNotFound, body)
	// Once deleted, the same invoice can be uploaded again.
	e.uploadOK(t, "f.xml", usualInvoice("cufe-del"))
}

func TestTheOriginalFileIsKept(t *testing.T) {
	e := newTestEnv(t)
	data := zipOf(t, "ad.xml", usualInvoice("cufe-file"))
	inv := e.uploadOK(t, `ad"0900123456.zip`, data)
	status, h, b := e.download(t, "admin", "/invoices/"+id(inv)+"/file")
	if status != http.StatusOK || !bytes.Equal(b, data) || h.Get("Content-Type") != "application/zip" {
		t.Fatalf("status %d, type %q, same bytes %v", status, h.Get("Content-Type"), bytes.Equal(b, data))
	}
	if cd := h.Get("Content-Disposition"); !bytes.Contains([]byte(cd), []byte(`filename="ad0900123456.zip"`)) {
		t.Fatalf("quotes must be removed from the file name: %q", cd)
	}
}

func TestWhatIsNotAnInvoiceIsRefused(t *testing.T) {
	e := newTestEnv(t)
	cases := []struct {
		name string
		data []byte
		code string
	}{
		{"f.pdf", []byte("%PDF-1.4"), "unsupported_invoice_file"},
		{"f.xml", []byte("<nope"), "unreadable_invoice"},
		{"f.xml", []byte(`<CreditNote><ID>1</ID></CreditNote>`), "not_an_invoice"},
	}
	for _, c := range cases {
		status, body := e.upload(t, "admin", c.name, c.data, e.site)
		testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
		testutil.ExpectCode(t, body, c.code)
	}
	status, body := e.upload(t, "admin", "f.xml", usualInvoice("cufe-site"), uuid.New())
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "site_not_found")
}

func TestOnlyAdminsHandleInvoices(t *testing.T) {
	e := newTestEnv(t)
	inv := e.uploadOK(t, "f.xml", usualInvoice("cufe-op"))
	status, body := e.upload(t, "operator", "f.xml", usualInvoice("cufe-op2"), e.site)
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	for _, r := range []struct{ method, path string }{
		{"GET", "/invoices"}, {"GET", "/invoices/" + id(inv)}, {"POST", "/invoices/" + id(inv) + "/receive"}, {"DELETE", "/invoices/" + id(inv)},
	} {
		status, body := e.request(t, "operator", r.method, r.path, nil)
		testutil.ExpectStatus(t, status, http.StatusForbidden, body)
	}
	status, _, _ = e.download(t, "operator", "/invoices/"+id(inv)+"/file")
	if status != http.StatusForbidden {
		t.Fatalf("operator download: %d", status)
	}
}
