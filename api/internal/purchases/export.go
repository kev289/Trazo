// Exports of a purchase list: Excel, CSV and a PDF ticket.
//
// The files are for people, so their headings come in the language the
// screen asked for (Spanish by default). Every export lists the same rows in
// the same order as the screen: grouped by supplier, no supplier last.
package purchases

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
	"github.com/xuri/excelize/v2"
)

// Export formats.
const (
	FormatXLSX = "xlsx"
	FormatCSV  = "csv"
	FormatPDF  = "pdf"
)

// ExportOptions say what to export and how.
type ExportOptions struct {
	Format string
	Lang   string // "es" or "en"
	// Supplier keeps only that supplier's items. nil = every item; a pointer
	// to "" = the items without a supplier.
	Supplier *string
	// Location is the time zone of the person exporting, for the date.
	Location *time.Location
}

// File is an export ready to download.
type File struct {
	Name        string
	ContentType string
	Body        []byte
}

type texts struct {
	title, site, date, supplier, noSupplier, sku, product, unit, quantity, stock, target, items string
}

var exportTexts = map[string]texts{
	"es": {
		title: "Lista de compras", site: "Sede", date: "Fecha", supplier: "Proveedor", noSupplier: "Sin proveedor",
		sku: "Código", product: "Producto", unit: "Unidad", quantity: "Cantidad", stock: "Stock actual", target: "Stock objetivo",
		items: "productos",
	},
	"en": {
		title: "Purchase list", site: "Site", date: "Date", supplier: "Supplier", noSupplier: "No supplier",
		sku: "Code", product: "Product", unit: "Unit", quantity: "Quantity", stock: "Current stock", target: "Target stock",
		items: "products",
	},
}

// Export renders the list in the format asked for.
func Export(l List, opts ExportOptions) (File, error) {
	t, ok := exportTexts[opts.Lang]
	if !ok {
		t = exportTexts["es"]
	}
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	items := filterBySupplier(l.Items, opts.Supplier)
	base := fmt.Sprintf("%s-%s-%s", slug(t.title), slug(l.SiteName), l.CreatedAt.In(opts.Location).Format("2006-01-02"))

	var buf bytes.Buffer
	var err error
	var f File
	switch opts.Format {
	case FormatXLSX:
		err = writeXLSX(&buf, l, items, t, opts)
		f = File{Name: base + ".xlsx", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"}
	case FormatCSV:
		err = writeCSV(&buf, items, t)
		f = File{Name: base + ".csv", ContentType: "text/csv; charset=utf-8"}
	case FormatPDF:
		err = writePDF(&buf, l, items, t, opts)
		f = File{Name: base + ".pdf", ContentType: "application/pdf"}
	default:
		return File{}, &ValidationError{Fields: map[string]string{"format": "invalid_format"}}
	}
	if err != nil {
		return File{}, err
	}
	f.Body = buf.Bytes()
	return f, nil
}

func filterBySupplier(items []Item, supplier *string) []Item {
	if supplier == nil {
		return items
	}
	want := strings.TrimSpace(*supplier)
	out := make([]Item, 0, len(items))
	for _, it := range items {
		has := ""
		if it.Supplier != nil {
			has = *it.Supplier
		}
		if strings.EqualFold(has, want) {
			out = append(out, it)
		}
	}
	return out
}

func supplierName(it Item, t texts) string {
	if it.Supplier == nil {
		return t.noSupplier
	}
	return *it.Supplier
}

// number writes a quantity without trailing zeros: 7, 2.5, 0.25.
func number(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func writeCSV(w io.Writer, items []Item, t texts) error {
	// A UTF-8 BOM, so Excel opens the accents right when the CSV is
	// double-clicked.
	if _, err := w.Write([]byte("\xEF\xBB\xBF")); err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	if err := cw.Write([]string{t.supplier, t.sku, t.product, t.unit, t.quantity, t.stock, t.target}); err != nil {
		return err
	}
	for _, it := range items {
		if err := cw.Write([]string{
			supplierName(it, t), csvSafe(it.SKU), csvSafe(it.ProductName), csvSafe(it.Unit),
			number(it.Quantity), number(it.Stock), number(it.TargetStock),
		}); err != nil {
			return err
		}
	}
	cw.Flush()
	return cw.Error()
}

// csvSafe stops a spreadsheet from running a value as a formula (a product
// named "=HYPERLINK(...)"): such a value gets a leading apostrophe.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func writeXLSX(w io.Writer, l List, items []Item, t texts, opts ExportOptions) error {
	x := excelize.NewFile()
	defer x.Close()
	sheet := t.title
	if err := x.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}

	bold, err := x.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}
	header, err := x.NewStyle(&excelize.Style{
		Font:   &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:   excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"0B0B0B"}},
		Border: []excelize.Border{{Type: "bottom", Color: "14B8A6", Style: 2}},
	})
	if err != nil {
		return err
	}

	// Two lines that say what the file is, then the table.
	rows := [][]any{
		{t.title, l.SiteName},
		{t.date, l.CreatedAt.In(opts.Location).Format("2006-01-02")},
		{},
		{t.supplier, t.sku, t.product, t.unit, t.quantity, t.stock, t.target},
	}
	for _, it := range items {
		// Text cells are set as strings, so a value that starts with "="
		// is never read as a formula.
		rows = append(rows, []any{supplierName(it, t), it.SKU, it.ProductName, it.Unit, it.Quantity, it.Stock, it.TargetStock})
	}
	for i, row := range rows {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		if err := x.SetSheetRow(sheet, cell, &row); err != nil {
			return err
		}
	}
	const headerRow = 4
	if err := x.SetCellStyle(sheet, "A1", "A2", bold); err != nil {
		return err
	}
	if err := x.SetCellStyle(sheet, fmt.Sprintf("A%d", headerRow), fmt.Sprintf("G%d", headerRow), header); err != nil {
		return err
	}
	last := headerRow + len(items)
	if err := x.AutoFilter(sheet, fmt.Sprintf("A%d:G%d", headerRow, last), nil); err != nil {
		return err
	}
	if err := x.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: headerRow, TopLeftCell: fmt.Sprintf("A%d", headerRow+1), ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	for col, width := range map[string]float64{"A": 24, "B": 16, "C": 40, "D": 10, "E": 12, "F": 14, "G": 16} {
		if err := x.SetColWidth(sheet, col, col, width); err != nil {
			return err
		}
	}
	return x.Write(w)
}

// The PDF ticket is 80 mm wide, like a thermal printer roll, and as long as
// the list needs. Each product has a box to tick while buying.
const (
	ticketWidth  = 80.0
	ticketMargin = 4.0
	lineHeight   = 4.6
)

func writePDF(w io.Writer, l List, items []Item, t texts, opts ExportOptions) error {
	groups := groupBySupplier(items, t)
	lines := 0
	for _, g := range groups {
		lines += 2 + 2*len(g.items)
	}
	height := 40 + float64(lines)*lineHeight

	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: ticketWidth, Ht: height}})
	pdf.SetMargins(ticketMargin, ticketMargin, ticketMargin)
	pdf.SetAutoPageBreak(false, 0)
	pdf.SetTitle(t.title, true)
	pdf.SetCreator("Trazo", true)
	tr := pdf.UnicodeTranslatorFromDescriptor("")
	pdf.AddPage()
	width := ticketWidth - 2*ticketMargin

	pdf.SetFont("Helvetica", "B", 12)
	pdf.CellFormat(width, 6, tr(t.title), "", 1, "L", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.CellFormat(width, lineHeight, tr(fmt.Sprintf("%s: %s", t.site, l.SiteName)), "", 1, "L", false, 0, "")
	pdf.CellFormat(width, lineHeight, tr(fmt.Sprintf("%s: %s · %d %s", t.date, l.CreatedAt.In(opts.Location).Format("2006-01-02"), len(items), t.items)), "", 1, "L", false, 0, "")

	for _, g := range groups {
		pdf.Ln(2)
		y := pdf.GetY()
		pdf.SetDrawColor(11, 11, 11)
		pdf.Line(ticketMargin, y, ticketWidth-ticketMargin, y)
		pdf.Ln(1)
		pdf.SetFont("Helvetica", "B", 9)
		pdf.CellFormat(width, lineHeight+0.6, tr(g.name), "", 1, "L", false, 0, "")
		for _, it := range g.items {
			y := pdf.GetY()
			// The box to tick.
			pdf.Rect(ticketMargin, y+0.9, 2.8, 2.8, "D")
			pdf.SetXY(ticketMargin+4.5, y)
			pdf.SetFont("Helvetica", "B", 9)
			qty := fmt.Sprintf("%s %s", number(it.Quantity), it.Unit)
			pdf.CellFormat(18, lineHeight, tr(qty), "", 0, "L", false, 0, "")
			pdf.SetFont("Helvetica", "", 9)
			pdf.CellFormat(width-22.5, lineHeight, tr(fit(pdf, tr, it.ProductName, width-22.5)), "", 1, "L", false, 0, "")
			pdf.SetX(ticketMargin + 22.5)
			pdf.SetFont("Courier", "", 7)
			pdf.CellFormat(width-22.5, lineHeight-0.6, tr(it.SKU), "", 1, "L", false, 0, "")
		}
	}
	if err := pdf.Error(); err != nil {
		return err
	}
	return pdf.Output(w)
}

type supplierGroup struct {
	name  string
	items []Item
}

func groupBySupplier(items []Item, t texts) []supplierGroup {
	var groups []supplierGroup
	for _, it := range items {
		name := supplierName(it, t)
		if len(groups) == 0 || groups[len(groups)-1].name != name {
			groups = append(groups, supplierGroup{name: name})
		}
		groups[len(groups)-1].items = append(groups[len(groups)-1].items, it)
	}
	return groups
}

// fit cuts a text that does not fit in width and ends it with "...".
func fit(pdf *fpdf.Fpdf, tr func(string) string, s string, width float64) string {
	if pdf.GetStringWidth(tr(s)) <= width {
		return s
	}
	r := []rune(s)
	for len(r) > 0 && pdf.GetStringWidth(tr(string(r)+"...")) > width {
		r = r[:len(r)-1]
	}
	return string(r) + "..."
}

// slug makes a safe file name part: "Sede Principal" -> "sede-principal".
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		case strings.ContainsRune("áàä", r):
			b.WriteRune('a')
			dash = false
		case strings.ContainsRune("éèë", r):
			b.WriteRune('e')
			dash = false
		case strings.ContainsRune("íìï", r):
			b.WriteRune('i')
			dash = false
		case strings.ContainsRune("óòö", r):
			b.WriteRune('o')
			dash = false
		case strings.ContainsRune("úùü", r):
			b.WriteRune('u')
			dash = false
		case r == 'ñ':
			b.WriteRune('n')
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteRune('-')
				dash = true
			}
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}
