package sheets_test

import (
	"bytes"
	"context"
	"encoding/csv"
	"net/http"
	"strings"
	"testing"

	"github.com/kev289/trazo/api/tests/integration/testutil"
)

// A CSV like the ones that come out of Excel in Spanish: semicolons and
// decimal commas. TOR-1 is at two sites; OLD-1 already exists.
const inventory = "Código;Descripción;U/M;Familia;Bodega;Ubicación;Existencia;Mínimo;Proveedor\n" +
	"TOR-1;Tornillo M6 x 20;und;Tornillería;Bodega Norte;C0706;12;5;Ferretería Norte\n" +
	"TOR-1;;;;Bodega Sur;;3;;\n" +
	"CAB-12;Cable 12 AWG;m;Eléctricos;Bodega Norte;;2,5;1;\n" +
	"GUA-L;Guantes talla L;par;;;;;2;\n" +
	"OLD-1;Producto viejo;und;;Bodega Norte;;1;;\n"

func TestPreviewSuggestsTheMapping(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "admin", "/imports/products/preview", "inventario.csv", []byte(inventory), nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["row_count"] != 5.0 {
		t.Fatalf("expected 5 rows, got %v", body["row_count"])
	}
	mapping := body["mapping"].(map[string]any)
	for field, col := range map[string]float64{"sku": 0, "name": 1, "unit": 2, "category": 3, "site": 4, "location": 5, "quantity": 6, "min_stock": 7, "supplier": 8} {
		if mapping[field] != col {
			t.Errorf("%s: got %v, want column %v", field, mapping[field], col)
		}
	}
}

func TestCheckListsTheFailingRowsAndWritesNothing(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options": options(t, map[string]any{"mapping": map[string]int{"sku": 0, "name": 1, "unit": 2, "category": 3, "site": 4, "location": 5, "quantity": 6, "min_stock": 7, "supplier": 8}}),
		"dry_run": "true",
	})
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if body["applied"] != false || body["products"] != 3.0 || body["entries"] != 3.0 || body["problem_count"] != 1.0 {
		t.Fatalf("unexpected check: %v", body)
	}
	problem := body["problems"].([]any)[0].(map[string]any)
	if problem["line"] != 6.0 || problem["problems"].(map[string]any)["sku"] != "sku_exists" {
		t.Fatalf("OLD-1 should fail as existing: %v", problem)
	}
	if n := e.count(t, `SELECT count(*) FROM products WHERE org_id = $1`, e.orgID); n != 1 {
		t.Fatalf("a check writes nothing, found %d products", n)
	}

	// Without skip_invalid the import stops on the failing row.
	status, body = e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options": options(t, map[string]any{"mapping": map[string]int{"sku": 0, "name": 1, "unit": 2}}),
	})
	testutil.ExpectStatus(t, status, http.StatusConflict, body)
	testutil.ExpectCode(t, body, "import_has_problems")
}

func TestImportCreatesProductsWithTheirOpeningStock(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options":      options(t, map[string]any{"mapping": map[string]int{"sku": 0, "name": 1, "unit": 2, "category": 3, "site": 4, "location": 5, "quantity": 6, "min_stock": 7, "supplier": 8}}),
		"skip_invalid": "true",
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)
	if body["applied"] != true || body["products"] != 3.0 {
		t.Fatalf("unexpected result: %v", body)
	}
	if cats := body["categories_created"].([]any); len(cats) != 2 {
		t.Fatalf("Tornillería and Eléctricos are new: %v", cats)
	}

	var qNorth, qSouth, cable float64
	var location, supplier string
	var min float64
	err := e.pool.QueryRow(context.Background(), `
		SELECT sn.quantity, ss.quantity, sn.location, p.supplier, p.min_stock
		FROM products p
		JOIN stock_levels sn ON sn.product_id = p.id AND sn.site_id = $2
		JOIN stock_levels ss ON ss.product_id = p.id AND ss.site_id = $3
		WHERE p.org_id = $1 AND p.sku = 'TOR-1'`, e.orgID, e.north, e.south).Scan(&qNorth, &qSouth, &location, &supplier, &min)
	if err != nil {
		t.Fatal(err)
	}
	if qNorth != 12 || qSouth != 3 || location != "C0706" || supplier != "Ferretería Norte" || min != 5 {
		t.Fatalf("TOR-1: %v %v %q %q %v", qNorth, qSouth, location, supplier, min)
	}
	if err := e.pool.QueryRow(context.Background(),
		`SELECT sl.quantity FROM stock_levels sl JOIN products p ON p.id = sl.product_id WHERE p.org_id = $1 AND p.sku = 'CAB-12'`, e.orgID).Scan(&cable); err != nil {
		t.Fatal(err)
	}
	if cable != 2.5 {
		t.Fatalf("the decimal comma should read as 2.5, got %v", cable)
	}
	// The opening stock is in the history as entries: 12 + 3 + 2.5.
	if n := e.count(t, `SELECT count(*) FROM movements WHERE org_id = $1 AND type = 'in'`, e.orgID); n != 3 {
		t.Fatalf("expected 3 entries, got %d", n)
	}
	// Gloves have no site and no quantity: a product with no stock yet.
	if n := e.count(t, `SELECT count(*) FROM stock_levels sl JOIN products p ON p.id = sl.product_id WHERE p.org_id = $1 AND p.sku = 'GUA-L'`, e.orgID); n != 0 {
		t.Fatalf("gloves should have no stock row, got %d", n)
	}
}

func TestImportRefusesBadOptions(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options": options(t, map[string]any{"mapping": map[string]int{"name": 1}}),
	})
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	if details := body["details"].(map[string]any); details["mapping.sku"] != "required" {
		t.Fatalf("unexpected details: %v", body)
	}
	status, body = e.upload(t, "admin", "/imports/products/preview", "inventario.xls", []byte("x"), nil)
	testutil.ExpectStatus(t, status, http.StatusBadRequest, body)
	testutil.ExpectCode(t, body, "unsupported_file")
}

func TestExportProductsGoesBackIn(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options":      options(t, map[string]any{"mapping": map[string]int{"sku": 0, "name": 1, "unit": 2, "site": 4, "location": 5, "quantity": 6}}),
		"skip_invalid": "true",
	})
	testutil.ExpectStatus(t, status, http.StatusCreated, body)

	code, data := e.download(t, "/exports/products?format=csv&lang=es")
	if code != http.StatusOK {
		t.Fatalf("export: %d %s", code, data)
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF")))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	// Header + TOR-1 twice (two sites) + CAB-12 + GUA-L (no site) + OLD-1 (no site).
	if len(rows) != 6 || rows[0][0] != "SKU" {
		t.Fatalf("unexpected export: %v", rows)
	}

	// The same file goes back in with the suggested mapping: every code is
	// already taken in this organization.
	status, body = e.upload(t, "admin", "/imports/products/preview", "back.csv", data, nil)
	testutil.ExpectStatus(t, status, http.StatusOK, body)
	if len(body["mapping"].(map[string]any)) < 11 {
		t.Fatalf("every column of the export should be recognized: %v", body["mapping"])
	}

	code, data = e.download(t, "/exports/products?format=xlsx&site_id="+e.south.String())
	if code != http.StatusOK || !bytes.HasPrefix(data, []byte("PK")) {
		t.Fatalf("xlsx export: %d", code)
	}
}

func TestExportMovements(t *testing.T) {
	e := newTestEnv(t)
	e.upload(t, "admin", "/imports/products", "inventario.csv", []byte(inventory), map[string]string{
		"options":      options(t, map[string]any{"mapping": map[string]int{"sku": 0, "name": 1, "unit": 2, "site": 4, "quantity": 6}}),
		"skip_invalid": "true",
	})
	code, data := e.download(t, "/exports/movements?format=csv&lang=en&tz=America/Bogota")
	if code != http.StatusOK {
		t.Fatalf("export: %d %s", code, data)
	}
	text := string(data)
	if !strings.Contains(text, "Date,Type,SKU") || strings.Count(text, ",Entry,") != 3 {
		t.Fatalf("unexpected export: %s", text)
	}
	code, _ = e.download(t, "/exports/movements?format=pdf")
	if code != http.StatusBadRequest {
		t.Fatalf("pdf is not a movements format, got %d", code)
	}
}

func TestOnlyAdminsImport(t *testing.T) {
	e := newTestEnv(t)
	status, body := e.upload(t, "operator", "/imports/products/preview", "inventario.csv", []byte(inventory), nil)
	testutil.ExpectStatus(t, status, http.StatusForbidden, body)
}
