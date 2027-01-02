package sheets

import (
	"encoding/json"
	"strings"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/categories"
)

const (
	maxText     = 200
	maxQuantity = 1_000_000
)

// Options are what the person chose in the wizard besides the mapping.
type Options struct {
	Mapping Mapping `json:"mapping"`
	// DefaultSiteID is the site for the rows whose file has no site column
	// or an empty cell.
	DefaultSiteID *uuid.UUID `json:"default_site_id"`
	// DefaultUnit is the unit for the rows with an empty unit.
	DefaultUnit string `json:"default_unit"`
}

// RowProblem is one row that cannot be imported, with a problem code per
// field ("sku": "required") that the frontend translates.
type RowProblem struct {
	Line     int               `json:"line"`
	SKU      string            `json:"sku"`
	Name     string            `json:"name"`
	Problems map[string]string `json:"problems"`
}

// catalog is what the import needs to know about the organization.
type catalog struct {
	categories map[string]categoryInfo // by normalized name
	sites      map[string]uuid.UUID    // by normalized name
	siteIDs    map[uuid.UUID]bool
	takenSKUs  map[string]bool // lowercase
	takenCodes map[string]bool // barcodes
}

type categoryInfo struct {
	ID     uuid.UUID
	Name   string
	Schema []categories.Field
}

// plan is a checked file, ready to write.
type plan struct {
	products      []plannedProduct
	newCategories []string // names, in the order they appear
	problems      []RowProblem
	rows          int // data rows that were read
}

type plannedProduct struct {
	SKU, Name, Unit string
	CategoryName    string // "" = none
	CategoryID      *uuid.UUID
	Supplier        *string
	Barcode         *string
	MinStock        float64
	TargetStock     *float64
	Stock           []plannedStock
}

type plannedStock struct {
	SiteID   uuid.UUID
	Quantity float64
	Location *string
}

// parsed is one row read with the mapping.
type parsed struct {
	line                            int
	sku, name, unit, category, site string
	location, supplier, barcode     string
	quantity, min, target           *float64
	problems                        map[string]string
}

// checkOptions validates the wizard's choices against the file.
func checkOptions(opts Options, headers []string, c catalog) map[string]string {
	fields := map[string]string{}
	known := map[string]bool{}
	for _, f := range Fields {
		known[f] = true
	}
	used := map[int]string{}
	for field, col := range opts.Mapping {
		switch {
		case !known[field]:
			fields["mapping."+field] = "unknown_field"
		case col < 0 || col >= len(headers):
			fields["mapping."+field] = "out_of_range"
		case used[col] != "":
			fields["mapping."+field] = "duplicate"
		default:
			used[col] = field
		}
	}
	if _, ok := opts.Mapping[FieldSKU]; !ok {
		fields["mapping.sku"] = "required"
	}
	if _, ok := opts.Mapping[FieldName]; !ok {
		fields["mapping.name"] = "required"
	}
	if opts.DefaultSiteID != nil && !c.siteIDs[*opts.DefaultSiteID] {
		fields["default_site_id"] = "site_not_found"
	}
	if len([]rune(opts.DefaultUnit)) > maxText {
		fields["default_unit"] = "too_long"
	}
	return fields
}

// buildPlan reads every row with the mapping and checks it against the rules
// of a product and against what the organization already has. It writes
// nothing, so the same function answers the preview and the import.
func buildPlan(t Table, opts Options, c catalog) plan {
	p := plan{rows: len(t.Rows)}
	bySKU := map[string]int{}     // lowercase sku -> index in p.products
	seenSite := map[string]bool{} // sku + site
	seenBarcode := map[string]string{}
	newCategory := map[string]bool{}
	defaultUnit := strings.TrimSpace(opts.DefaultUnit)

	for _, row := range t.Rows {
		r := readRow(row, opts.Mapping)
		if r.unit == "" {
			r.unit = defaultUnit
		}
		if r.sku == "" {
			r.problems[FieldSKU] = "required"
		}

		key := strings.ToLower(r.sku)
		idx, repeated := bySKU[key]
		if !repeated {
			// The first row of a SKU carries the product's fields.
			if r.name == "" {
				r.problems[FieldName] = "required"
			}
			if r.unit == "" {
				r.problems[FieldUnit] = "required"
			}
			if r.sku != "" && c.takenSKUs[key] {
				r.problems[FieldSKU] = "sku_exists"
			}
			if r.barcode != "" {
				if c.takenCodes[r.barcode] {
					r.problems[FieldBarcode] = "barcode_exists"
				} else if other, dup := seenBarcode[r.barcode]; dup && other != key {
					r.problems[FieldBarcode] = "duplicate_in_file"
				}
			}
			if r.min != nil && *r.min < 0 {
				r.problems[FieldMin] = "negative"
			}
			if r.target != nil {
				min := 0.0
				if r.min != nil {
					min = *r.min
				}
				if *r.target < 0 {
					r.problems[FieldTarget] = "negative"
				} else if *r.target < min {
					r.problems[FieldTarget] = "below_min"
				}
			}
		} else if r.name != "" && !strings.EqualFold(r.name, p.products[idx].Name) {
			// The same code with another name is most likely two different
			// products typed with the same code.
			r.problems[FieldSKU] = "sku_repeated_different"
		}

		var category *categoryInfo
		if r.category != "" && !repeated {
			if info, ok := c.categories[normalize(r.category)]; ok {
				category = &info
				// A category whose template asks for attributes cannot get
				// products without them; the file has no attribute columns.
				if problems := categories.ValidateAttributes(info.Schema, map[string]any{}); len(problems) > 0 {
					r.problems[FieldCategory] = "category_needs_attributes"
				}
			}
		}

		var siteID uuid.UUID
		hasSite := false
		if r.site != "" {
			if id, ok := c.sites[normalize(r.site)]; ok {
				siteID, hasSite = id, true
			} else {
				r.problems[FieldSite] = "site_not_found"
			}
		} else if opts.DefaultSiteID != nil {
			siteID, hasSite = *opts.DefaultSiteID, true
		}
		wantsStock := (r.quantity != nil && *r.quantity != 0) || r.location != ""
		if wantsStock && !hasSite && r.problems[FieldSite] == "" {
			r.problems[FieldSite] = "required"
		}
		if r.quantity != nil && *r.quantity < 0 {
			r.problems[FieldQuantity] = "negative"
		}
		if hasSite && r.sku != "" {
			k := key + "|" + siteID.String()
			if seenSite[k] {
				r.problems[FieldSite] = "duplicate_site_row"
			}
			seenSite[k] = true
		}

		if len(r.problems) > 0 {
			p.problems = append(p.problems, RowProblem{Line: r.line, SKU: r.sku, Name: r.name, Problems: r.problems})
			continue
		}

		if !repeated {
			prod := plannedProduct{SKU: r.sku, Name: r.name, Unit: r.unit, TargetStock: r.target}
			if r.min != nil {
				prod.MinStock = *r.min
			}
			prod.Supplier = optional(r.supplier)
			prod.Barcode = optional(r.barcode)
			if category != nil {
				prod.CategoryID = &category.ID
			} else if r.category != "" {
				prod.CategoryName = r.category
				if n := normalize(r.category); !newCategory[n] {
					newCategory[n] = true
					p.newCategories = append(p.newCategories, r.category)
				}
			}
			if r.barcode != "" {
				seenBarcode[r.barcode] = key
			}
			bySKU[key] = len(p.products)
			idx = len(p.products)
			p.products = append(p.products, prod)
		}
		if hasSite && (wantsStock || r.quantity != nil) {
			q := 0.0
			if r.quantity != nil {
				q = *r.quantity
			}
			p.products[idx].Stock = append(p.products[idx].Stock, plannedStock{SiteID: siteID, Quantity: q, Location: optional(r.location)})
		}
	}
	return p
}

func readRow(row Row, m Mapping) parsed {
	r := parsed{line: row.Line, problems: map[string]string{}}
	text := func(field string) string {
		col, ok := m[field]
		if !ok || col >= len(row.Cells) {
			return ""
		}
		v := strings.TrimSpace(row.Cells[col])
		if len([]rune(v)) > maxText {
			r.problems[field] = "too_long"
		}
		return v
	}
	number := func(field string) *float64 {
		v := text(field)
		if v == "" {
			return nil
		}
		n, ok := ParseNumber(v)
		switch {
		case !ok:
			r.problems[field] = "must_be_number"
			return nil
		case n > maxQuantity || n < -maxQuantity:
			r.problems[field] = "too_large"
			return nil
		}
		return &n
	}
	r.sku = text(FieldSKU)
	r.name = text(FieldName)
	r.unit = text(FieldUnit)
	r.category = text(FieldCategory)
	r.site = text(FieldSite)
	r.location = text(FieldLocation)
	r.supplier = text(FieldSupplier)
	r.barcode = text(FieldBarcode)
	r.quantity = number(FieldQuantity)
	r.min = number(FieldMin)
	r.target = number(FieldTarget)
	return r
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func parseSchema(raw []byte) []categories.Field {
	var fields []categories.Field
	_ = json.Unmarshal(raw, &fields)
	return fields
}
