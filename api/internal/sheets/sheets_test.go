package sheets

import (
	"bytes"
	"encoding/csv"
	"testing"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/kev289/trazo/api/internal/categories"
)

func xlsxFile(t *testing.T, rows [][]any) []byte {
	t.Helper()
	x := excelize.NewFile()
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := x.SetSheetRow("Sheet1", cell, &row); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := x.Write(&buf); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestReadXLSXSkipsBlankRowsAndReadsRawNumbers(t *testing.T) {
	data := xlsxFile(t, [][]any{
		{},
		{"Código", "Descripción", "Existencia"},
		{"TOR-1", "Tornillo", 1500.5},
		{},
		{"TOR-2", "Tuerca"},
	})
	tab, err := ReadTable("inventario.XLSX", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(tab.Headers) != 3 || tab.Headers[0] != "Código" {
		t.Fatalf("unexpected headers: %v", tab.Headers)
	}
	if len(tab.Rows) != 2 || tab.Rows[0].Line != 3 || tab.Rows[0].Cells[2] != "1500.5" || tab.Rows[1].Line != 5 {
		t.Fatalf("unexpected rows: %+v", tab.Rows)
	}
	if len(tab.Rows[1].Cells) != 3 {
		t.Fatalf("short rows are padded to the header: %v", tab.Rows[1].Cells)
	}
}

func TestReadCSVWithSemicolonAndBOM(t *testing.T) {
	data := []byte("\xEF\xBB\xBFsku;nombre;cantidad\nA-1;Guante talla L;2,5\n")
	tab, err := ReadTable("x.csv", data)
	if err != nil {
		t.Fatal(err)
	}
	if tab.Headers[0] != "sku" || tab.Rows[0].Cells[2] != "2,5" {
		t.Fatalf("unexpected table: %+v", tab)
	}
}

func TestReadRejectsOtherFiles(t *testing.T) {
	if _, err := ReadTable("x.xls", []byte("x")); err != ErrUnsupportedFile {
		t.Fatalf("expected ErrUnsupportedFile, got %v", err)
	}
	if _, err := ReadTable("x.xlsx", []byte("not a zip")); err != ErrUnreadableFile {
		t.Fatalf("expected ErrUnreadableFile, got %v", err)
	}
	if _, err := ReadTable("x.csv", []byte("\n\n")); err != ErrEmptyFile {
		t.Fatalf("expected ErrEmptyFile, got %v", err)
	}
}

func TestSuggestMapping(t *testing.T) {
	m := SuggestMapping([]string{"Código", "Descripción", "U/M", "Código de barras", "Existencias", "Stock mínimo", "Bodega", "Nota"})
	want := Mapping{FieldSKU: 0, FieldName: 1, FieldUnit: 2, FieldBarcode: 3, FieldQuantity: 4, FieldMin: 5, FieldSite: 6}
	if len(m) != len(want) {
		t.Fatalf("got %v, want %v", m, want)
	}
	for f, c := range want {
		if m[f] != c {
			t.Fatalf("%s: got column %d, want %d (%v)", f, m[f], c, m)
		}
	}
}

func TestParseNumber(t *testing.T) {
	cases := map[string]float64{"12": 12, "2.5": 2.5, "2,5": 2.5, "1.234,5": 1234.5, "1,234.5": 1234.5, " 7 ": 7, "-3": -3}
	for in, want := range cases {
		if got, ok := ParseNumber(in); !ok || got != want {
			t.Errorf("ParseNumber(%q) = %v, %v; want %v", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "doce", "1,2,3"} {
		if _, ok := ParseNumber(bad); ok {
			t.Errorf("ParseNumber(%q) should fail", bad)
		}
	}
}

var (
	siteA = uuid.New()
	siteB = uuid.New()
	bolts = uuid.New()
)

func testCatalog() catalog {
	return catalog{
		categories: map[string]categoryInfo{
			"tornilleria": {ID: uuid.New(), Name: "Tornillería"},
			"pinturas": {ID: uuid.New(), Name: "Pinturas", Schema: []categories.Field{
				{Key: "color", Label: "Color", Type: categories.TypeText, Required: true},
			}},
		},
		sites:      map[string]uuid.UUID{"bodega norte": siteA, "bodega sur": siteB},
		siteIDs:    map[uuid.UUID]bool{siteA: true, siteB: true},
		takenSKUs:  map[string]bool{"old-1": true},
		takenCodes: map[string]bool{"7701234567890": true},
	}
}

var headers = []string{"sku", "nombre", "unidad", "categoria", "sede", "ubicacion", "cantidad", "minimo", "objetivo", "proveedor", "ean"}

func table(rows ...[]string) Table {
	t := Table{Headers: headers}
	for i, r := range rows {
		t.Rows = append(t.Rows, Row{Line: i + 2, Cells: fit(r, len(headers))})
	}
	return t
}

func planOf(t Table, opts Options) plan {
	if opts.Mapping == nil {
		opts.Mapping = SuggestMapping(headers)
	}
	return buildPlan(t, opts, testCatalog())
}

func TestPlanCreatesProductsWithStockPerSite(t *testing.T) {
	p := planOf(table(
		[]string{"TOR-1", "Tornillo M6", "und", "tornillería", "Bodega Norte", "C0706", "12", "5", "20", "Ferretería", ""},
		[]string{"tor-1", "", "", "", "Bodega Sur", "", "3"},
		[]string{"LIJ-80", "Lija 80", "hoja", "Abrasivos", "Bodega Norte"},
	), Options{})
	if len(p.problems) != 0 {
		t.Fatalf("unexpected problems: %+v", p.problems)
	}
	if len(p.products) != 2 {
		t.Fatalf("expected 2 products, got %d", len(p.products))
	}
	screw := p.products[0]
	if screw.CategoryID == nil || screw.MinStock != 5 || *screw.TargetStock != 20 || *screw.Supplier != "Ferretería" {
		t.Fatalf("unexpected product: %+v", screw)
	}
	if len(screw.Stock) != 2 || screw.Stock[0].Quantity != 12 || *screw.Stock[0].Location != "C0706" || screw.Stock[1].SiteID != siteB {
		t.Fatalf("a repeated SKU adds stock at another site: %+v", screw.Stock)
	}
	if len(p.newCategories) != 1 || p.newCategories[0] != "Abrasivos" || p.products[1].CategoryName != "Abrasivos" {
		t.Fatalf("an unknown category is created: %v", p.newCategories)
	}
	if len(p.products[1].Stock) != 0 {
		t.Fatalf("a row with a site but no quantity or location gets no stock: %+v", p.products[1].Stock)
	}
}

func TestPlanReportsEveryProblemOfARow(t *testing.T) {
	p := planOf(table(
		[]string{"", "", ""},
		[]string{"OLD-1", "Ya existe", "und"},
		[]string{"NEW-1", "Con EAN tomado", "und", "", "", "", "", "", "", "", "7701234567890"},
		[]string{"NEW-2", "Objetivo bajo", "und", "", "", "", "", "10", "4"},
		[]string{"NEW-3", "Sede rara", "und", "", "Bodega Este", "", "2"},
		[]string{"NEW-4", "Sin sede", "und", "", "", "", "2"},
		[]string{"NEW-5", "Pintura", "galón", "Pinturas"},
		[]string{"NEW-6", "Cantidad mala", "und", "", "Bodega Norte", "", "doce"},
	), Options{})
	if len(p.products) != 0 {
		t.Fatalf("no row should pass: %+v", p.products)
	}
	want := []map[string]string{
		{"sku": "required", "name": "required", "unit": "required"},
		{"sku": "sku_exists"},
		{"barcode": "barcode_exists"},
		{"target_stock": "below_min"},
		{"site": "site_not_found"},
		{"site": "required"},
		{"category": "category_needs_attributes"},
		{"quantity": "must_be_number"},
	}
	if len(p.problems) != len(want) {
		t.Fatalf("expected %d problems, got %+v", len(want), p.problems)
	}
	for i, w := range want {
		for field, code := range w {
			if p.problems[i].Problems[field] != code {
				t.Errorf("line %d: %s = %q, want %q (%v)", p.problems[i].Line, field, p.problems[i].Problems[field], code, p.problems[i].Problems)
			}
		}
	}
}

func TestPlanUsesTheDefaultsAndCatchesRepeatedRows(t *testing.T) {
	p := planOf(table(
		[]string{"A-1", "Guante", "", "", "", "", "4"},
		[]string{"A-1", "", "", "", "", "", "1"},
		[]string{"A-1", "Otra cosa", "", "", "Bodega Sur", "", "1"},
	), Options{DefaultSiteID: &siteA, DefaultUnit: "par"})
	if len(p.products) != 1 || p.products[0].Unit != "par" || p.products[0].Stock[0].SiteID != siteA {
		t.Fatalf("unexpected products: %+v", p.products)
	}
	if len(p.problems) != 2 || p.problems[0].Problems["site"] != "duplicate_site_row" || p.problems[1].Problems["sku"] != "sku_repeated_different" {
		t.Fatalf("unexpected problems: %+v", p.problems)
	}
}

func TestCheckOptions(t *testing.T) {
	other := uuid.New()
	fields := checkOptions(Options{Mapping: Mapping{FieldName: 1, FieldUnit: 1, "color": 0, FieldQuantity: 99}, DefaultSiteID: &other}, headers, testCatalog())
	want := map[string]string{
		"mapping.sku": "required", "mapping.unit": "duplicate", "mapping.color": "unknown_field",
		"mapping.quantity": "out_of_range", "default_site_id": "site_not_found",
	}
	for k, v := range want {
		if fields[k] != v {
			t.Errorf("%s = %q, want %q (%v)", k, fields[k], v, fields)
		}
	}
}

func TestExportCSVEscapesFormulas(t *testing.T) {
	f, err := render("productos", []string{"SKU", "Nombre", "Cantidad"}, [][]any{{"A-1", "=HYPERLINK(\"x\")", 2.5}, {"A-2", nil, nil}}, ExportOptions{Format: FormatCSV})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(f.Body, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if rows[1][1] != `'=HYPERLINK("x")` || rows[1][2] != "2.5" || rows[2][1] != "" {
		t.Fatalf("unexpected rows: %v", rows)
	}
}

func TestExportXLSXRoundTripsThroughTheReader(t *testing.T) {
	f, err := render("productos", productHeaders["es"], [][]any{{"A-1", "Guante", "par", nil, "Bodega Norte", "C1", 4.0, 2.0, nil, nil, nil, nil}}, ExportOptions{Format: FormatXLSX})
	if err != nil {
		t.Fatal(err)
	}
	tab, err := ReadTable("back.xlsx", f.Body)
	if err != nil {
		t.Fatal(err)
	}
	m := SuggestMapping(tab.Headers)
	for _, field := range []string{FieldSKU, FieldName, FieldUnit, FieldCategory, FieldSite, FieldLocation, FieldQuantity, FieldMin, FieldTarget, FieldSupplier, FieldBarcode} {
		if _, ok := m[field]; !ok {
			t.Errorf("the export's heading for %s is not recognized by the import (%v)", field, tab.Headers)
		}
	}
	if tab.Rows[0].Cells[m[FieldQuantity]] != "4" {
		t.Fatalf("unexpected row: %v", tab.Rows[0].Cells)
	}
}
