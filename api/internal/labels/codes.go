// The two codes printed on every label, as grids of modules.
//
// A "module" is the smallest square (QR) or bar (Code 128) of a code. The
// encoders from boombuler/barcode return an image where each pixel is one
// module. Instead of pasting that image into the PDF, the renderer draws one
// black rectangle per run of dark modules: the result is vector, so it stays
// sharp on any printer and the PDF stays small.
package labels

import (
	"fmt"
	"image"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/qr"
)

// Matrix is a code as a grid: Dark(x, y) says whether that module is black.
type Matrix struct {
	Width, Height int
	dark          []bool
}

// Dark reports whether the module at column x, row y is black.
func (m Matrix) Dark(x, y int) bool {
	return m.dark[y*m.Width+x]
}

// QRLevel is the error correction of the QR. Level Q rebuilds up to about 25%
// of the code: a label in a maintenance area can be dirty or scratched and
// still be read. The cost is a slightly denser code than level M.
const QRLevel = qr.Q

// QRMatrix encodes content (the product's URL) as a QR code.
func QRMatrix(content string) (Matrix, error) {
	code, err := qr.Encode(content, QRLevel, qr.Auto)
	if err != nil {
		return Matrix{}, fmt.Errorf("encoding QR: %w", err)
	}
	return toMatrix(code), nil
}

// Code128Matrix encodes content (the SKU) as a Code 128 barcode, the
// symbology that USB scanners read out of the box. It only takes ASCII: a SKU
// with "ñ" or an accent returns an error, and that label goes without bars.
func Code128Matrix(content string) (Matrix, error) {
	code, err := code128.Encode(content)
	if err != nil {
		return Matrix{}, fmt.Errorf("encoding Code 128: %w", err)
	}
	return toMatrix(code), nil
}

// toMatrix reads the image pixel by pixel. A Code 128 image is one pixel
// high: every bar is a column.
func toMatrix(code barcode.Barcode) Matrix {
	b := code.Bounds()
	m := Matrix{Width: b.Dx(), Height: b.Dy(), dark: make([]bool, b.Dx()*b.Dy())}
	for y := 0; y < m.Height; y++ {
		for x := 0; x < m.Width; x++ {
			m.dark[y*m.Width+x] = isDark(code, b.Min.X+x, b.Min.Y+y)
		}
	}
	return m
}

func isDark(img image.Image, x, y int) bool {
	r, g, b, _ := img.At(x, y).RGBA()
	return (r+g+b)/3 < 0x8000
}
