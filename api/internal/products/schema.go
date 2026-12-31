package products

import "slices"

// SchemaField is one field of a category's template, for example:
//
//	{"key": "diameter_mm", "label": "Diameter", "type": "number", "required": true}
type SchemaField struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"` // "number", "text" or "option"
	Required bool     `json:"required"`
	Options  []string `json:"options"` // only for type "option"
}

// validateAttributes checks a product's attributes against its category's
// schema and returns a field -> problem code map (empty if everything is fine).
// The codes ("required", "must_be_number"...) are fixed so the frontend can
// translate them; see ValidationError in service.go.
//
// It is a pure function (it touches neither the database nor the network), so
// it is easy to test: see schema_test.go.
func validateAttributes(schema []SchemaField, attributes map[string]any) map[string]string {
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
		case "number":
			if _, ok := value.(float64); !ok {
				problems[field.Key] = "must_be_number"
			}
		case "text":
			if _, ok := value.(string); !ok {
				problems[field.Key] = "must_be_text"
			}
		case "option":
			text, ok := value.(string)
			if !ok || !slices.Contains(field.Options, text) {
				problems[field.Key] = "invalid_option"
			}
		default:
			// TODO: once the categories module exists, check there that the
			// type is known when the category is created. Until then, an
			// unknown type is not checked.
		}
	}

	// Attributes the schema does not ask for are rejected, so the catalog does
	// not fill up with made-up or misspelled keys ("diameter" vs "diameter_mm").
	for key := range attributes {
		if !known[key] {
			problems[key] = "unknown_attribute"
		}
	}
	return problems
}
