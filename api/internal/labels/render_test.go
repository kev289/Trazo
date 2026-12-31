package labels

import (
	"bytes"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/go-pdf/fpdf"
	"github.com/google/uuid"
)

func TestLayoutsFitTheirPage(t *testing.T) {
	for name, l := range Layouts {
		width := l.MarginLeft*2 + float64(l.Columns)*l.Width + float64(l.Columns-1)*l.GapX
		height := l.MarginTop*2 + float64(l.Rows)*l.Height + float64(l.Rows-1)*l.GapY
		// The sheets are symmetric: margins on both sides add up to the page.
		if math.Abs(width-l.PageWidth) > 0.1 || math.Abs(height-l.PageHeight) > 0.1 {
			t.Errorf("%s: the labels measure %.2f x %.2f mm on a %.2f x %.2f page", name, width, height, l.PageWidth, l.PageHeight)
		}
		if l.Name != name {
			t.Errorf("%s: Name is %q", name, l.Name)
		}
	}
}

func TestLayoutPosition(t *testing.T) {
	l := Layouts["letter-2x5"]
	page, x, y := l.Position(0)
	if page != 0 || x != l.MarginLeft || y != l.MarginTop {
		t.Fatalf("slot 0: page %d at %.2f, %.2f", page, x, y)
	}
	// Slot 3 is the second column of the second row.
	_, x, y = l.Position(3)
	if x != l.MarginLeft+l.Width+l.GapX || y != l.MarginTop+l.Height {
		t.Fatalf("slot 3 at %.2f, %.2f", x, y)
	}
	// Slot 10 starts the second sheet.
	if page, _, _ := l.Position(10); page != 1 {
		t.Fatalf("slot 10 on page %d, expected 1", page)
	}
}

func TestQRMatrix(t *testing.T) {
	m, err := QRMatrix("https://app.trazo.test/q/" + uuid.NewString())
	if err != nil {
		t.Fatal(err)
	}
	// A QR is square, and its three corner finders make the top left module black.
	if m.Width != m.Height || m.Width < 21 || !m.Dark(0, 0) {
		t.Fatalf("unexpected QR of %d x %d", m.Width, m.Height)
	}
}

func TestCode128Matrix(t *testing.T) {
	m, err := Code128Matrix("TOR-M6-20")
	if err != nil {
		t.Fatal(err)
	}
	// One row of bars that starts and ends black (start and stop patterns).
	if m.Height != 1 || !m.Dark(0, 0) || !m.Dark(m.Width-1, 0) {
		t.Fatalf("unexpected Code 128 of %d x %d", m.Width, m.Height)
	}
	if _, err := Code128Matrix("TORNILLO-ÑANDÚ"); err == nil {
		t.Fatal("Code 128 should reject characters outside ASCII")
	}
}

func sampleLabels(n int) []Label {
	loc := "C0706"
	out := make([]Label, n)
	for i := range out {
		out[i] = Label{
			ProductID: uuid.New(),
			SKU:       "TOR-M6-20",
			Name:      "Tornillo cabeza hexagonal M6 x 20 acero inoxidable con arandela de presión",
			Location:  &loc,
			URL:       "https://app.trazo.test/q/" + uuid.NewString(),
		}
	}
	return out
}

// pages counts the pages of a PDF. Each page object has "/Type /Page"
// (and the page tree "/Type /Pages", which the regexp leaves out).
func pages(pdf []byte) int {
	return len(regexp.MustCompile(`/Type /Page\b`).FindAll(pdf, -1))
}

func TestPDFPages(t *testing.T) {
	cases := []struct {
		layout string
		labels int
		start  int
		pages  int
	}{
		{"letter-2x5", 1, 1, 1},
		{"letter-2x5", 10, 1, 1},
		{"letter-2x5", 11, 1, 2},
		{"letter-2x5", 4, 8, 2}, // starts at slot 8: 3 on the first sheet, 1 on the second
		{"letter-3x10", 30, 1, 1},
		{"letter-3x10", 31, 1, 2},
	}
	for _, tc := range cases {
		var buf bytes.Buffer
		err := PDF{}.Render(&buf, sampleLabels(tc.labels), Options{Layout: Layouts[tc.layout], Start: tc.start})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.HasPrefix(buf.Bytes(), []byte("%PDF-")) {
			t.Fatalf("%s: the output is not a PDF", tc.layout)
		}
		if got := pages(buf.Bytes()); got != tc.pages {
			t.Errorf("%s with %d labels from slot %d: %d pages, expected %d", tc.layout, tc.labels, tc.start, got, tc.pages)
		}
	}
}

func TestPDFWithoutBarsForNonASCIISKU(t *testing.T) {
	lb := sampleLabels(1)
	lb[0].SKU = "ARANDELA-Ñ"
	var buf bytes.Buffer
	if err := (PDF{}).Render(&buf, lb, Options{Layout: Layouts[DefaultLayout], Start: 1}); err != nil {
		t.Fatalf("a SKU that Code 128 cannot encode should still print: %v", err)
	}
}

func TestFitLines(t *testing.T) {
	pdf := newTestPDF()
	lines := fitLines(pdf, strings.Repeat("palabra ", 40), 50, 2)
	if len(lines) != 2 || !strings.HasSuffix(lines[1], "...") {
		t.Fatalf("expected 2 lines, the last one cut: %q", lines)
	}
	for _, line := range lines {
		if pdf.GetStringWidth(line) > 50 {
			t.Fatalf("line %q is wider than 50 mm", line)
		}
	}
	if got := fitLines(pdf, "Corto", 50, 2); len(got) != 1 || got[0] != "Corto" {
		t.Fatalf("a short text should stay as it is: %q", got)
	}
}

func newTestPDF() *fpdf.Fpdf {
	pdf := fpdf.New("P", "mm", "Letter", "")
	pdf.AddPage()
	pdf.SetFont("Helvetica", "", 10)
	return pdf
}
