package sheets

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// The fields of Trazo a column can be mapped to.
const (
	FieldSKU      = "sku"
	FieldName     = "name"
	FieldUnit     = "unit"
	FieldCategory = "category"
	FieldSite     = "site"
	FieldLocation = "location"
	FieldQuantity = "quantity"
	FieldMin      = "min_stock"
	FieldTarget   = "target_stock"
	FieldSupplier = "supplier"
	FieldBarcode  = "barcode"
)

// Fields in the order the wizard shows them.
var Fields = []string{
	FieldSKU, FieldName, FieldUnit, FieldCategory, FieldSite, FieldLocation,
	FieldQuantity, FieldMin, FieldTarget, FieldSupplier, FieldBarcode,
}

// Mapping says which column (0 = the first) holds each field. A field that
// is not in the map is not in the file.
type Mapping map[string]int

// headerNames are the usual column names for each field, in Spanish and
// English, already normalized (lowercase, no accents, single spaces). They
// include the headings Trazo's own export writes.
var headerNames = map[string][]string{
	FieldSKU:      {"sku", "codigo", "cod", "referencia", "ref", "code", "item", "codigo interno", "part number"},
	FieldName:     {"nombre", "producto", "descripcion", "articulo", "name", "product", "description", "item name"},
	FieldUnit:     {"unidad", "und", "un", "um", "u m", "unidad de medida", "unit", "uom"},
	FieldCategory: {"categoria", "familia", "grupo", "tipo", "linea", "category", "family", "group", "type"},
	FieldSite:     {"sede", "bodega", "almacen", "planta", "site", "warehouse", "store"},
	FieldLocation: {"ubicacion", "estante", "posicion", "location", "shelf", "bin"},
	FieldQuantity: {"cantidad", "stock", "existencia", "existencias", "saldo", "inventario", "quantity", "qty", "on hand", "stock actual", "current stock"},
	FieldMin:      {"minimo", "stock minimo", "min", "minimo de stock", "minimum", "min stock", "minimum stock", "reorder point"},
	FieldTarget:   {"objetivo", "stock objetivo", "maximo", "stock maximo", "max", "target", "target stock", "maximum", "max stock"},
	FieldSupplier: {"proveedor", "supplier", "vendor", "provider"},
	FieldBarcode:  {"codigo de barras", "ean", "ean13", "barcode", "upc", "bar code"},
}

// SuggestMapping matches the headers against the usual names. Each column
// and each field is used once; the first column that matches a field wins.
func SuggestMapping(headers []string) Mapping {
	m := Mapping{}
	used := map[int]bool{}
	for _, field := range Fields {
		for i, h := range headers {
			if used[i] {
				continue
			}
			if matches(normalize(h), headerNames[field]) {
				m[field] = i
				used[i] = true
				break
			}
		}
	}
	return m
}

func matches(h string, names []string) bool {
	for _, n := range names {
		if h == n {
			return true
		}
	}
	return false
}

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// normalize lowercases, removes accents and punctuation, and joins spaces:
// "Código  de Barras" -> "codigo de barras", "U/M" -> "u m".
func normalize(s string) string {
	t, _, err := transform.String(stripMarks, strings.ToLower(s))
	if err != nil {
		t = strings.ToLower(s)
	}
	var b strings.Builder
	space := false
	for _, r := range t {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == 'ñ' {
			if space && b.Len() > 0 {
				b.WriteByte(' ')
			}
			b.WriteRune(r)
			space = false
		} else {
			space = true
		}
	}
	return b.String()
}

// ParseNumber reads a quantity as people type it: "12", "2.5", "2,5",
// "1.234,5" or "1,234.5". With both a point and a comma, the last one is the
// decimal mark. A lone comma is a decimal mark, as in Colombia. ok is false
// for text that is not a number.
func ParseNumber(s string) (float64, bool) {
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" {
		return 0, false
	}
	dot, comma := strings.LastIndex(s, "."), strings.LastIndex(s, ",")
	switch {
	case dot >= 0 && comma >= 0 && comma > dot:
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	case dot >= 0 && comma >= 0:
		s = strings.ReplaceAll(s, ",", "")
	case comma >= 0:
		if strings.Count(s, ",") > 1 {
			return 0, false
		}
		s = strings.Replace(s, ",", ".", 1)
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
