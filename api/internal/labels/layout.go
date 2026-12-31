package labels

// Layout describes a sheet of stickers: the page and where each label sits.
// Every measure is in millimeters.
//
// The two layouts are the most common letter-size sheets (the Avery numbers
// are how stores sell them; other brands use the same sizes). Adding one is
// adding an entry to Layouts: the drawing adapts to the size of the label.
type Layout struct {
	Name       string
	PageWidth  float64
	PageHeight float64
	MarginTop  float64 // from the top edge of the page to the first row
	MarginLeft float64 // from the left edge to the first column
	Width      float64 // of one label
	Height     float64
	GapX       float64 // space between two columns
	GapY       float64 // space between two rows
	Columns    int
	Rows       int
}

// Layouts by the name the API takes in ?layout=.
var Layouts = map[string]Layout{
	// 10 labels of 4" x 2" (Avery 5163 / 8163). Room for a big QR, the bars
	// and two lines of name: the default.
	"letter-2x5": {
		Name: "letter-2x5", PageWidth: 215.9, PageHeight: 279.4,
		MarginTop: 12.7, MarginLeft: 3.97, Width: 101.6, Height: 50.8,
		GapX: 4.76, Columns: 2, Rows: 5,
	},
	// 30 labels of 2.63" x 1" (Avery 5160 / 8160). Small shelves and bins.
	"letter-3x10": {
		Name: "letter-3x10", PageWidth: 215.9, PageHeight: 279.4,
		MarginTop: 12.7, MarginLeft: 4.76, Width: 66.675, Height: 25.4,
		GapX: 3.175, Columns: 3, Rows: 10,
	},
}

// DefaultLayout is used when the request does not say one.
const DefaultLayout = "letter-2x5"

// PerPage is how many labels fit on one sheet.
func (l Layout) PerPage() int {
	return l.Columns * l.Rows
}

// Position gives the page (from 0) and the top left corner of the label in
// slot i (from 0), filling each row from left to right.
func (l Layout) Position(i int) (page int, x, y float64) {
	page = i / l.PerPage()
	slot := i % l.PerPage()
	col, row := slot%l.Columns, slot/l.Columns
	x = l.MarginLeft + float64(col)*(l.Width+l.GapX)
	y = l.MarginTop + float64(row)*(l.Height+l.GapY)
	return page, x, y
}
