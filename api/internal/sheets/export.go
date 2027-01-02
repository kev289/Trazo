package sheets

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Export formats.
const (
	FormatXLSX = "xlsx"
	FormatCSV  = "csv"
)

// maxExportRows caps one export. Past it, the filters (site, dates) narrow it.
const maxExportRows = 50_000

// ExportOptions say what to export and how.
type ExportOptions struct {
	Format   string
	Lang     string // "es" or "en"
	SiteID   *uuid.UUID
	From, To *time.Time // movements only; To is exclusive
	Location *time.Location
}

// File is an export ready to download.
type File struct {
	Name        string
	ContentType string
	Body        []byte
}

// The headings of the products export are the names the import recognizes
// (see headerNames), so the file goes back in without mapping anything.
var productHeaders = map[string][]string{
	"es": {"SKU", "Nombre", "Unidad", "Categoría", "Sede", "Ubicación", "Cantidad", "Mínimo", "Stock objetivo", "Proveedor", "Código de barras", "Mínimo de la sede"},
	"en": {"SKU", "Name", "Unit", "Category", "Site", "Location", "Quantity", "Minimum", "Target stock", "Supplier", "Barcode", "Site minimum"},
}

var movementHeaders = map[string][]string{
	"es": {"Fecha", "Tipo", "SKU", "Producto", "Cantidad", "Unidad", "Sede", "Otra sede", "Usuario", "Nota"},
	"en": {"Date", "Type", "SKU", "Product", "Quantity", "Unit", "Site", "Other site", "User", "Note"},
}

var movementTypes = map[string]map[string]string{
	"es": {"in": "Entrada", "out": "Salida", "adjustment": "Ajuste", "transfer": "Transferencia"},
	"en": {"in": "Entry", "out": "Exit", "adjustment": "Adjustment", "transfer": "Transfer"},
}

var exportNames = map[string][2]string{
	"es": {"productos", "movimientos"},
	"en": {"products", "movements"},
}

func lang(l string) string {
	if _, ok := productHeaders[l]; ok {
		return l
	}
	return "es"
}

// ExportProducts writes every product with its stock per active site.
func (r *Repo) ExportProducts(ctx context.Context, orgID uuid.UUID, opts ExportOptions) (File, error) {
	rows, err := r.q.ExportProductRows(ctx, sqlcdb.ExportProductRowsParams{OrgID: orgID, SiteID: opts.SiteID, RowLimit: maxExportRows})
	if err != nil {
		return File{}, err
	}
	l := lang(opts.Lang)
	table := [][]any{}
	for _, row := range rows {
		table = append(table, []any{
			row.Sku, row.Name, row.Unit, text(row.CategoryName), text(row.SiteName), text(row.Location),
			num(row.Quantity), row.MinStock, num(row.TargetStock), text(row.Supplier), text(row.Barcode), num(row.SiteMinStock),
		})
	}
	return render(exportNames[l][0], productHeaders[l], table, opts)
}

// ExportMovements writes the history, newest first, with the same filters
// as the history screen.
func (r *Repo) ExportMovements(ctx context.Context, orgID uuid.UUID, opts ExportOptions) (File, error) {
	rows, err := r.q.ListMovements(ctx, sqlcdb.ListMovementsParams{
		OrgID: orgID, SiteID: opts.SiteID, CreatedFrom: opts.From, CreatedTo: opts.To,
		RowLimit: maxExportRows, RowOffset: 0,
	})
	if err != nil {
		return File{}, err
	}
	l := lang(opts.Lang)
	table := [][]any{}
	for _, m := range rows {
		table = append(table, []any{
			m.CreatedAt.In(opts.Location).Format("2006-01-02 15:04"), movementTypes[l][m.Type],
			m.ProductSku, m.ProductName, m.Quantity, m.ProductUnit, m.SiteName, text(m.CounterpartSiteName),
			m.UserName, text(m.Note),
		})
	}
	return render(exportNames[l][1], movementHeaders[l], table, opts)
}

func render(base string, headers []string, rows [][]any, opts ExportOptions) (File, error) {
	if opts.Location == nil {
		opts.Location = time.UTC
	}
	name := fmt.Sprintf("trazo-%s-%s", base, time.Now().In(opts.Location).Format("2006-01-02"))
	var buf bytes.Buffer
	switch opts.Format {
	case FormatXLSX:
		if err := writeXLSX(&buf, base, headers, rows); err != nil {
			return File{}, err
		}
		return File{Name: name + ".xlsx", ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Body: buf.Bytes()}, nil
	case FormatCSV:
		if err := writeCSV(&buf, headers, rows); err != nil {
			return File{}, err
		}
		return File{Name: name + ".csv", ContentType: "text/csv; charset=utf-8", Body: buf.Bytes()}, nil
	}
	return File{}, &ValidationError{Fields: map[string]string{"format": "invalid_format"}}
}

func writeXLSX(buf *bytes.Buffer, sheet string, headers []string, rows [][]any) error {
	x := excelize.NewFile()
	defer x.Close()
	if err := x.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	// The streaming writer keeps memory flat for a long history.
	sw, err := x.NewStreamWriter(sheet)
	if err != nil {
		return err
	}
	bold, err := x.NewStyle(&excelize.Style{Font: &excelize.Font{Bold: true}})
	if err != nil {
		return err
	}
	// The header stays in sight while scrolling (must be set before any row).
	if err := sw.SetPanes(&excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
		return err
	}
	head := make([]any, len(headers))
	for i, h := range headers {
		head[i] = excelize.Cell{StyleID: bold, Value: h}
	}
	if err := sw.SetRow("A1", head); err != nil {
		return err
	}
	for i, row := range rows {
		cells := make([]any, len(row))
		for j, v := range row {
			// nil stays an empty cell; text is written as text, so a value
			// that starts with "=" never becomes a formula.
			cells[j] = v
		}
		cell, _ := excelize.CoordinatesToCellName(1, i+2)
		if err := sw.SetRow(cell, cells); err != nil {
			return err
		}
	}
	if err := sw.Flush(); err != nil {
		return err
	}
	return x.Write(buf)
}

func writeCSV(buf *bytes.Buffer, headers []string, rows [][]any) error {
	buf.WriteString("\xEF\xBB\xBF") // so Excel opens the accents right
	w := csv.NewWriter(buf)
	if err := w.Write(headers); err != nil {
		return err
	}
	for _, row := range rows {
		rec := make([]string, len(row))
		for i, v := range row {
			switch v := v.(type) {
			case nil:
			case string:
				rec[i] = csvSafe(v)
			case float64:
				rec[i] = strconv.FormatFloat(v, 'f', -1, 64)
			default:
				rec[i] = fmt.Sprint(v)
			}
		}
		if err := w.Write(rec); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// csvSafe stops a spreadsheet from running a value as a formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

func text(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

func num(v *float64) any {
	if v == nil {
		return nil
	}
	return *v
}
