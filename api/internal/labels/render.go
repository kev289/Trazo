package labels

import "io"

// Renderer turns labels into a file. The PDF is the only one for now; ZPL
// (the language of Zebra label printers) will be a second Renderer with the
// same three methods, registered in the handler under "zpl". Nothing else in
// the module has to change: the service already gives each label its data.
type Renderer interface {
	ContentType() string
	FileExtension() string
	Render(w io.Writer, labels []Label, opts Options) error
}

// Options are the print settings that do not depend on the products.
type Options struct {
	Layout Layout
	// Start is the first free slot of the first sheet, from 1. It lets you
	// reuse a sheet that already has some labels used: with 7, printing
	// starts at the seventh label.
	Start int
}
