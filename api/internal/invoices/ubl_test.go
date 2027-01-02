package invoices

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

func fixture(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile("testdata/invoice.xml")
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// attached wraps the invoice the way DIAN's AttachedDocument does: the
// invoice goes inside a CDATA in the attachment's description.
func attached(inv []byte) []byte {
	body := strings.TrimPrefix(string(inv), `<?xml version="1.0" encoding="UTF-8"?>`)
	return []byte(`<?xml version="1.0" encoding="UTF-8"?>
<AttachedDocument xmlns="urn:oasis:names:specification:ubl:schema:xsd:AttachedDocument-2"
  xmlns:cac="urn:oasis:names:specification:ubl:schema:xsd:CommonAggregateComponents-2"
  xmlns:cbc="urn:oasis:names:specification:ubl:schema:xsd:CommonBasicComponents-2">
  <cbc:ID>AD-1</cbc:ID>
  <cac:Attachment><cac:ExternalReference><cbc:MimeCode>text/xml</cbc:MimeCode>
  <cbc:Description><![CDATA[` + body + `]]></cbc:Description></cac:ExternalReference></cac:Attachment>
</AttachedDocument>`)
}

func zipped(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for name, data := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		f.Write(data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func checkParsed(t *testing.T, p Parsed) {
	t.Helper()
	if p.Number != "FE-1001" || p.CUFE != "cufe-test-0001" || p.Currency != "COP" {
		t.Fatalf("header = %+v", p)
	}
	if p.SupplierNIT != "900123456" || p.SupplierName != "Ferretería Demo S.A.S." || p.BuyerNIT != "800987654" {
		t.Fatalf("parties = %q %q %q", p.SupplierNIT, p.SupplierName, p.BuyerNIT)
	}
	if p.IssueDate == nil || p.IssueDate.Format("2006-01-02") != "2026-12-15" {
		t.Fatalf("issue date = %v", p.IssueDate)
	}
	if p.Subtotal != 20000 || p.TaxTotal != 3800 || p.Total != 23800 {
		t.Fatalf("totals = %v %v %v", p.Subtotal, p.TaxTotal, p.Total)
	}
	if len(p.Lines) != 2 {
		t.Fatalf("lines = %d", len(p.Lines))
	}
	l := p.Lines[0]
	if l.Number != 1 || l.Description != "Tornillo hexagonal M6 x 20" || l.SellerCode != "TH-M6-20" ||
		l.StandardCode != "7700000000017" || l.Quantity != 10 || l.UnitCode != "94" ||
		l.UnitPrice != 1500 || l.LineTotal != 15000 || l.TaxAmount != 2850 || l.TaxPercent != 19 {
		t.Fatalf("line 1 = %+v", l)
	}
	// The price is for 2 units (BaseQuantity), so the unit price is half.
	if p.Lines[1].UnitPrice != 2500 || p.Lines[1].StandardCode != "" {
		t.Fatalf("line 2 = %+v", p.Lines[1])
	}
}

func TestParseInvoiceXML(t *testing.T) {
	p, err := Parse("factura.XML", fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	checkParsed(t, p)
}

func TestParseAttachedDocument(t *testing.T) {
	p, err := Parse("ad.xml", attached(fixture(t)))
	if err != nil {
		t.Fatal(err)
	}
	checkParsed(t, p)
}

func TestParseZip(t *testing.T) {
	data := zipped(t, map[string][]byte{
		"readme.txt":       []byte("not an invoice"),
		"ad0900123456.xml": attached(fixture(t)),
	})
	p, err := Parse("z.zip", data)
	if err != nil {
		t.Fatal(err)
	}
	checkParsed(t, p)
}

func TestParseErrors(t *testing.T) {
	cases := []struct {
		name string
		data []byte
		want error
	}{
		{"factura.pdf", []byte("%PDF"), ErrUnsupportedFile},
		{"f.xml", []byte("not xml at all <"), ErrUnreadable},
		{"f.xml", []byte(`<CreditNote><ID>1</ID></CreditNote>`), ErrNotAnInvoice},
		{"f.xml", []byte(`<Invoice><ID>1</ID></Invoice>`), ErrNotAnInvoice},
		{"f.zip", []byte("PK broken"), ErrUnreadable},
		{"f.zip", zipped(t, map[string][]byte{"a.txt": []byte("x")}), ErrNotAnInvoice},
	}
	for _, c := range cases {
		if _, err := Parse(c.name, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s %q: err = %v, want %v", c.name, c.data[:min(len(c.data), 20)], err, c.want)
		}
	}
}

func TestPerUnit(t *testing.T) {
	ten := 10.0
	zero := 0.0
	if v := perUnit(15000, &ten); v == nil || *v != 1500 {
		t.Fatalf("perUnit = %v", v)
	}
	if perUnit(15000, &zero) != nil || perUnit(15000, nil) != nil {
		t.Fatal("perUnit without units must be nil")
	}
}
