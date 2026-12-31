package products

import "testing"

// Table-driven test: a list of cases and a single loop that goes through
// them. It is the most common way to write tests in Go.
func TestValidateAttributes(t *testing.T) {
	schema := []SchemaField{
		{Key: "diameter_mm", Type: "number", Required: true},
		{Key: "material", Type: "text"},
		{Key: "thread", Type: "option", Options: []string{"standard", "reverse"}},
	}

	cases := []struct {
		name       string
		attributes map[string]any
		problems   []string // keys that should come back with a problem
	}{
		{"all good", map[string]any{"diameter_mm": 6.0, "material": "steel", "thread": "reverse"}, nil},
		{"only the required one", map[string]any{"diameter_mm": 6.0}, nil},
		{"missing the required one", map[string]any{"thread": "standard"}, []string{"diameter_mm"}},
		{"number as text", map[string]any{"diameter_mm": "6"}, []string{"diameter_mm"}},
		{"option that does not exist", map[string]any{"diameter_mm": 6.0, "thread": "left"}, []string{"thread"}},
		{"made-up attribute", map[string]any{"diameter_mm": 6.0, "color": "red"}, []string{"color"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := validateAttributes(schema, c.attributes)
			if len(got) != len(c.problems) {
				t.Fatalf("expected problems in %v, got %v", c.problems, got)
			}
			for _, key := range c.problems {
				if _, ok := got[key]; !ok {
					t.Errorf("expected a problem in %q, got %v", key, got)
				}
			}
		})
	}
}
