package categories

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Field types a template can use.
const (
	TypeNumber = "number" // a JSON number: 6, 20.5
	TypeText   = "text"   // free text: "stainless steel"
	TypeOption = "option" // one value from a closed list: "hex", "allen"
)

// Limits that keep a template readable and the JSON small.
const (
	maxFields      = 40
	maxOptions     = 100
	maxLabelLength = 60
	maxUnitLength  = 20
	maxOptionLen   = 60
	maxNameLength  = 80
)

// keyPattern: lowercase letters, digits and "_", starting with a letter. The
// key is what goes in the product's JSON ({"diameter_mm": 6}), so it has to be
// stable and safe to use as an identifier anywhere (code, CSV, reports).
var keyPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,39}$`)

// Field is one field of a category's template, for example:
//
//	{"key": "diameter_mm", "label": "Diameter", "type": "number", "unit": "mm", "required": true}
//	{"key": "head", "label": "Head", "type": "option", "options": ["hex", "allen"]}
//
// Label, unit and options are written by the organization in its own language,
// so the app shows them as they are and does not translate them.
type Field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Unit     string   `json:"unit,omitempty"` // only for "number": mm, kg, L...
	Required bool     `json:"required"`
	Options  []string `json:"options,omitempty"` // only for "option"
}

// ValidateSchema cleans a template (trims spaces) and checks it. It returns
// the clean template and a map of problems keyed by position, for example
// {"attribute_schema.2.key": "duplicate_attribute_key"}, so the screen can mark the
// exact row. An empty map means the template is fine.
//
// Like ValidateAttributes, it is a pure function: see schema_test.go.
func ValidateSchema(fields []Field) ([]Field, map[string]string) {
	problems := map[string]string{}
	if len(fields) > maxFields {
		problems["attribute_schema"] = "too_many_fields"
		return fields, problems
	}

	clean := make([]Field, 0, len(fields))
	seen := map[string]bool{}
	for i, f := range fields {
		at := func(part string) string { return fmt.Sprintf("attribute_schema.%d.%s", i, part) }

		f.Key = strings.TrimSpace(f.Key)
		f.Label = strings.TrimSpace(f.Label)
		f.Unit = strings.TrimSpace(f.Unit)

		switch {
		case f.Key == "":
			problems[at("key")] = "required"
		case !keyPattern.MatchString(f.Key):
			problems[at("key")] = "invalid_attribute_key"
		case seen[f.Key]:
			problems[at("key")] = "duplicate_attribute_key"
		}
		seen[f.Key] = true

		switch {
		case f.Label == "":
			problems[at("label")] = "required"
		case len([]rune(f.Label)) > maxLabelLength:
			problems[at("label")] = "too_long"
		}

		switch f.Type {
		case TypeNumber:
			if len([]rune(f.Unit)) > maxUnitLength {
				problems[at("unit")] = "too_long"
			}
		case TypeText:
			if f.Unit != "" {
				problems[at("unit")] = "unit_only_for_number"
			}
		case TypeOption:
			if f.Unit != "" {
				problems[at("unit")] = "unit_only_for_number"
			}
		default:
			problems[at("type")] = "invalid_field_type"
		}

		// Options: cleaned and checked only for "option". Any other type must
		// not carry them, so a text field does not look like a closed list.
		if f.Type == TypeOption {
			options := make([]string, 0, len(f.Options))
			for _, o := range f.Options {
				o = strings.TrimSpace(o)
				switch {
				case o == "":
					continue // an empty line in the editor is ignored
				case len([]rune(o)) > maxOptionLen:
					problems[at("options")] = "too_long"
				case slices.Contains(options, o):
					problems[at("options")] = "duplicate_option"
				}
				options = append(options, o)
			}
			switch {
			case len(options) == 0:
				problems[at("options")] = "options_required"
			case len(options) > maxOptions:
				problems[at("options")] = "too_many_options"
			}
			f.Options = options
		} else if len(f.Options) > 0 {
			problems[at("options")] = "options_only_for_option"
		}

		clean = append(clean, f)
	}
	return clean, problems
}

// ValidateAttributes checks a product's attributes against its category's
// template and returns a field -> problem code map (empty if everything is
// fine). The codes ("required", "must_be_number"...) are fixed so the frontend
// can translate them.
//
// The products module calls it when a product is saved, and this module calls
// it for every product of a category before a new template is saved.
func ValidateAttributes(schema []Field, attributes map[string]any) map[string]string {
	problems := map[string]string{}
	known := map[string]bool{}

	for _, field := range schema {
		known[field.Key] = true

		value, present := attributes[field.Key]
		if !present || value == nil {
			if field.Required {
				problems[field.Key] = "required"
			}
			continue
		}

		// encoding/json turns JSON numbers into float64 and strings into
		// string; that is why we ask for those types.
		switch field.Type {
		case TypeNumber:
			if _, ok := value.(float64); !ok {
				problems[field.Key] = "must_be_number"
			}
		case TypeText:
			text, ok := value.(string)
			if !ok {
				problems[field.Key] = "must_be_text"
			} else if field.Required && strings.TrimSpace(text) == "" {
				problems[field.Key] = "required"
			}
		case TypeOption:
			text, ok := value.(string)
			if !ok || !slices.Contains(field.Options, text) {
				problems[field.Key] = "invalid_option"
			}
		}
		// ValidateSchema only lets known types into a template, so there is
		// no "unknown type" case here.
	}

	// Attributes the template does not ask for are rejected, so the catalog
	// does not fill up with made-up or misspelled keys ("diameter" vs "diameter_mm").
	for key := range attributes {
		if !known[key] {
			problems[key] = "unknown_attribute"
		}
	}
	return problems
}
