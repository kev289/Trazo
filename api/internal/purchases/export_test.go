package purchases

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

func sampleList() List {
	return List{
		ID: uuid.New(), SiteName: "Sede Principal", Status: StatusOpen,
		CreatedAt: time.Date(2027, 1, 2, 3, 0, 0, 0, time.UTC),
		Items: []Item{
			{SKU: "TOR-M6-20", ProductName: "Tornillo M6 x 20", Unit: "unidad", Supplier: ptr("Ferretería Norte"), Quantity: 18, Stock: 2, TargetStock: 20},
			{SKU: "GUA-2020", ProductName: "=HYPERLINK(\"x\")", Unit: "metro", Quantity: 2.5, Stock: 1, TargetStock: 3.5},
		},
	}
}

func TestExportCSV(t *testing.T) {
	f, err := Export(sampleList(), ExportOptions{Format: FormatCSV, Lang: "es"})
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "lista-de-compras-sede-principal-2027-01-02.csv" || !strings.HasPrefix(f.ContentType, "text/csv") {
		t.Fatalf("unexpected file: %s %s", f.Name, f.ContentType)
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(f.Body, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 || rows[0][0] != "Proveedor" || rows[1][0] != "Ferretería Norte" || rows[1][4] != "18" {
		t.Fatalf("unexpected rows: %v", rows)
	}
	if rows[2][0] != "Sin proveedor" || rows[2][2] != `'=HYPERLINK("x")` || rows[2][4] != "2.5" {
		t.Fatalf("a formula must be escaped and no supplier named: %v", rows[2])
	}
}

func TestExportXLSX(t *testing.T) {
	f, err := Export(sampleList(), ExportOptions{Format: FormatXLSX, Lang: "en"})
	if err != nil {
		t.Fatal(err)
	}
	x, err := excelize.OpenReader(bytes.NewReader(f.Body))
	if err != nil {
		t.Fatal(err)
	}
	defer x.Close()
	rows, err := x.GetRows("Purchase list")
	if err != nil {
		t.Fatal(err)
	}
	if rows[3][0] != "Supplier" || rows[4][2] != "Tornillo M6 x 20" || rows[4][4] != "18" || rows[5][2] != `=HYPERLINK("x")` {
		t.Fatalf("unexpected rows: %v", rows)
	}
	if formula, _ := x.GetCellFormula("Purchase list", "C6"); formula != "" {
		t.Fatalf("a product name must never become a formula, got %q", formula)
	}
}

func TestExportPDF(t *testing.T) {
	f, err := Export(sampleList(), ExportOptions{Format: FormatPDF})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(f.Body, []byte("%PDF-")) || f.ContentType != "application/pdf" {
		t.Fatalf("not a PDF: %q", f.Body[:min(len(f.Body), 8)])
	}
}

func TestExportOneSupplier(t *testing.T) {
	none := ""
	f, err := Export(sampleList(), ExportOptions{Format: FormatCSV, Supplier: &none})
	if err != nil {
		t.Fatal(err)
	}
	rows, _ := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(f.Body, []byte("\xEF\xBB\xBF")))).ReadAll()
	if len(rows) != 2 || rows[1][1] != "GUA-2020" {
		t.Fatalf("expected only the item without a supplier, got %v", rows)
	}
}

func TestExportUnknownFormat(t *testing.T) {
	if _, err := Export(sampleList(), ExportOptions{Format: "doc"}); err == nil {
		t.Fatal("expected an error")
	}
}

func TestSlug(t *testing.T) {
	if got := slug("Bodega Mantenimiento Ñ #2"); got != "bodega-mantenimiento-n-2" {
		t.Fatalf("got %q", got)
	}
}
