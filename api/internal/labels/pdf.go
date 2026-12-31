package labels

import (
	"fmt"
	"io"
	"strings"

	"github.com/go-pdf/fpdf"
)

// PDF draws the labels on sticker sheets, ready to print at 100% scale.
type PDF struct{}

func (PDF) ContentType() string   { return "application/pdf" }
func (PDF) FileExtension() string { return "pdf" }

// Every label follows the same design, scaled to its size:
//
//	┌──────────────────────────────────────┐
//	│ ┌────────┐  Name of the product,      │
//	│ │   QR   │  up to two lines           │
//	│ │        │  SKU                       │
//	│ └────────┘  ║║│║║│║║ (Code 128)       │
//	│             Location                  │
//	└──────────────────────────────────────┘
//
// The QR is a square as tall as the label minus the padding. The text and
// the bars go in the column to its right. Font sizes follow the label's
// height, so the small layout gets small text without its own code.
func (PDF) Render(w io.Writer, labels []Label, opts Options) error {
	l := opts.Layout
	pdf := fpdf.NewCustom(&fpdf.InitType{
		UnitStr: "mm",
		Size:    fpdf.SizeType{Wd: l.PageWidth, Ht: l.PageHeight},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0) // positions are computed, never flowed
	pdf.SetTitle("Trazo labels", true)
	pdf.SetCreator("Trazo", true)

	// The built-in PDF fonts (Helvetica) use the Windows-1252 encoding, not
	// UTF-8. The translator turns "Tornillo cabeza Allen ñ" into those bytes,
	// so Spanish accents print right without shipping a font file.
	tr := pdf.UnicodeTranslatorFromDescriptor("")

	page := -1
	for i, lb := range labels {
		p, x, y := l.Position(opts.Start - 1 + i)
		for page < p {
			pdf.AddPage()
			page++
		}
		if err := drawLabel(pdf, tr, l, x, y, lb); err != nil {
			return fmt.Errorf("label of %s: %w", lb.SKU, err)
		}
	}
	if err := pdf.Error(); err != nil {
		return err
	}
	return pdf.Output(w)
}

func drawLabel(pdf *fpdf.Fpdf, tr func(string) string, l Layout, x, y float64, lb Label) error {
	// QR on the left. A reader needs a white border of 4 modules around it
	// (the "quiet zone"), and the matrix does not include it. So the label's
	// height is split into the QR's modules plus 4 on each side, and that
	// border is also the padding of the whole label.
	qrMatrix, err := QRMatrix(lb.URL)
	if err != nil {
		return err
	}
	module := l.Height / float64(qrMatrix.Width+8)
	pad := 4 * module
	qrSize := module * float64(qrMatrix.Width)
	drawMatrix(pdf, qrMatrix, x+pad, y+pad, module, module)

	// Text column on the right, after the QR's quiet zone.
	colX := x + pad + qrSize + pad
	colW := x + l.Width - pad - colX
	cursor := y + pad

	// Font sizes in points (1 pt = 0.3528 mm), relative to the label height.
	namePt := l.Height * 0.22
	smallPt := l.Height * 0.17
	lineH := func(pt float64) float64 { return pt * 0.3528 * 1.2 }

	pdf.SetFont("Helvetica", "B", namePt)
	for _, line := range fitLines(pdf, tr(lb.Name), colW, 2) {
		pdf.Text(colX, cursor+lineH(namePt)*0.8, line)
		cursor += lineH(namePt)
	}

	pdf.SetFont("Courier", "", smallPt)
	cursor += lineH(smallPt) * 0.2
	pdf.Text(colX, cursor+lineH(smallPt)*0.8, truncate(pdf, tr(lb.SKU), colW))
	cursor += lineH(smallPt)

	// Code 128 under the SKU. A SKU it cannot encode (non-ASCII) is left
	// without bars: the QR and the text still identify the product.
	if bars, err := Code128Matrix(lb.SKU); err == nil {
		barH := l.Height * 0.28
		barModule := colW / float64(bars.Width+20) // 10 modules of quiet zone each side
		drawMatrix(pdf, bars, colX+10*barModule, cursor+lineH(smallPt)*0.2, barModule, barH)
		cursor += lineH(smallPt)*0.2 + barH
	}

	if lb.Location != nil && *lb.Location != "" {
		pdf.SetFont("Helvetica", "", smallPt)
		bottom := y + l.Height - pad
		pdf.Text(colX, bottom-lineH(smallPt)*0.2, truncate(pdf, tr(*lb.Location), colW))
	}
	return nil
}

// drawMatrix paints the dark modules. Neighbors in the same row become one
// rectangle, which makes the PDF lighter than one square per module.
func drawMatrix(pdf *fpdf.Fpdf, m Matrix, x, y, moduleW, moduleH float64) {
	pdf.SetFillColor(0, 0, 0)
	for row := 0; row < m.Height; row++ {
		for col := 0; col < m.Width; {
			if !m.Dark(col, row) {
				col++
				continue
			}
			start := col
			for col < m.Width && m.Dark(col, row) {
				col++
			}
			pdf.Rect(x+float64(start)*moduleW, y+float64(row)*moduleH, float64(col-start)*moduleW, moduleH, "F")
		}
	}
}

// fitLines wraps text (already in Windows-1252, one byte per character) into
// at most max lines of the given width. If it does not fit, the last line
// ends with "...". fpdf has SplitText, but it reads the text as UTF-8 and
// would break the accents after the translation, so the wrap is done here.
func fitLines(pdf *fpdf.Fpdf, text string, width float64, max int) []string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(text) {
		next := word
		if line != "" {
			next = line + " " + word
		}
		if line == "" || pdf.GetStringWidth(next) <= width {
			line = next
			continue
		}
		lines = append(lines, line)
		line = word
	}
	if line != "" {
		lines = append(lines, line)
	}
	if len(lines) > max {
		rest := strings.Join(lines[max-1:], " ")
		lines = append(lines[:max-1], rest)
	}
	for i := range lines {
		lines[i] = truncate(pdf, lines[i], width)
	}
	return lines
}

// truncate cuts text (one byte per character) so it fits the width with the
// current font.
func truncate(pdf *fpdf.Fpdf, text string, width float64) string {
	if pdf.GetStringWidth(text) <= width {
		return text
	}
	const dots = "..."
	for len(text) > 0 && pdf.GetStringWidth(text+dots) > width {
		text = text[:len(text)-1]
	}
	return text + dots
}
