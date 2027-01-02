// Package sheets brings spreadsheets in and out of Trazo (roadmap step 2).
//
// Import: most customers start from an Excel or a CSV. The wizard sends the
// file, Trazo reads its columns and suggests which one is which field (code,
// name, unit, category, site, location, quantity, minimum, target, supplier,
// barcode), the person confirms the mapping, Trazo checks every row and lists
// the ones that fail, and only then creates the products, with their opening
// stock as "in" movements, in one transaction.
//
// Export: the products with their stock per site, in the same columns the
// import reads (so a file can go out, be edited and come back), and the
// movement history.
package sheets

import (
	"bytes"
	"encoding/csv"
	"errors"
	"io"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

const (
	// MaxFileSize is the largest file the import takes (5 MB).
	MaxFileSize = 5 << 20
	// MaxRows is the largest number of data rows one import takes.
	MaxRows = 5000
	maxCols = 60
)

// Errors of reading a file. The handler answers each with its own code.
var (
	ErrUnsupportedFile = errors.New("the file must be .xlsx or .csv")
	ErrUnreadableFile  = errors.New("the file could not be read")
	ErrEmptyFile       = errors.New("the file has no rows")
	ErrTooManyRows     = errors.New("the file has too many rows")
)

// Table is a file read into text: its header and its data rows, every row as
// long as the header. Line is the row's number in the file (1 = the first),
// so a problem can be pointed out where the person sees it.
type Table struct {
	Headers []string
	Rows    []Row
}

type Row struct {
	Line  int
	Cells []string
}

// ReadTable reads an .xlsx (its first sheet) or a .csv. The header is the
// first row that is not empty; blank rows are skipped.
func ReadTable(name string, data []byte) (Table, error) {
	var raw [][]string
	var err error
	switch strings.ToLower(path.Ext(name)) {
	case ".xlsx":
		raw, err = readXLSX(data)
	case ".csv":
		raw, err = readCSV(data)
	default:
		return Table{}, ErrUnsupportedFile
	}
	if err != nil {
		return Table{}, err
	}

	t := Table{}
	for i, cells := range raw {
		cells = trimCells(cells)
		if len(cells) == 0 {
			continue
		}
		if t.Headers == nil {
			t.Headers = cells
			continue
		}
		if len(t.Rows) == MaxRows {
			return Table{}, ErrTooManyRows
		}
		t.Rows = append(t.Rows, Row{Line: i + 1, Cells: cells})
	}
	if t.Headers == nil {
		return Table{}, ErrEmptyFile
	}
	if len(t.Headers) > maxCols {
		t.Headers = t.Headers[:maxCols]
	}
	for i := range t.Rows {
		t.Rows[i].Cells = fit(t.Rows[i].Cells, len(t.Headers))
	}
	return t, nil
}

func readXLSX(data []byte) ([][]string, error) {
	f, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		return nil, ErrUnreadableFile
	}
	defer f.Close()
	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, ErrEmptyFile
	}
	// RawCellValue: a number comes as it is stored (1500, 2.5), not as the
	// cell shows it ("1.500", "2,5"), so the language of the file does not
	// matter.
	rows, err := f.GetRows(sheets[0], excelize.Options{RawCellValue: true})
	if err != nil {
		return nil, ErrUnreadableFile
	}
	return rows, nil
}

// readCSV accepts a comma or a semicolon (Excel in Spanish saves CSV with
// ";"), and a UTF-8 BOM at the start.
func readCSV(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(data) {
		// Old Excel versions save CSV in Windows-1252; the accents would
		// come out broken, so it is better to ask for the .xlsx.
		return nil, ErrUnreadableFile
	}
	firstLine := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		firstLine = data[:i]
	}
	r := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(firstLine, []byte(";")) > bytes.Count(firstLine, []byte(",")) {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	var rows [][]string
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, ErrUnreadableFile
		}
		rows = append(rows, rec)
		if len(rows) > MaxRows+50 {
			return nil, ErrTooManyRows
		}
	}
	return rows, nil
}

// trimCells trims every cell and drops the empty ones at the end; a row with
// nothing in it comes back empty.
func trimCells(cells []string) []string {
	out := make([]string, len(cells))
	last := -1
	for i, c := range cells {
		out[i] = strings.TrimSpace(c)
		if out[i] != "" {
			last = i
		}
	}
	return out[:last+1]
}

func fit(cells []string, n int) []string {
	if len(cells) >= n {
		return cells[:n]
	}
	return append(cells, make([]string, n-len(cells))...)
}
