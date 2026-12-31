package categories

import "testing"

// Table-driven tests: a list of cases and a single loop that goes through
// them. It is the most common way to write tests in Go.
func TestValidateAttributes(t *testing.T) {
	schema := []Field{
		{Key: "diameter_mm", Type: TypeNumber, Unit: "mm", Required: true},
		{Key: "material", Type: TypeText},
		{Key: "thread", Type: TypeOption, Options: []string{"standard", "reverse"}},
	}

	cases := []struct {
		name       string
		attributes map[string]any
		problems   []string // keys that should come back with a problem
	}{
		{"all good", map[string]any{"diameter_mm": 6.0, "material": "steel", "thread": "reverse"}, nil},
		{"only the required one", map[string]any{"diameter_mm": 6.0}, nil},
		{"missing the required one", map[string]any{"thread": "standard"}, []string{"diameter_mm"}},
		{"required one as null", map[string]any{"diameter_mm": nil}, []string{"diameter_mm"}},
		{"number as text", map[string]any{"diameter_mm": "6"}, []string{"diameter_mm"}},
		{"text as number", map[string]any{"diameter_mm": 6.0, "material": 3.0}, []string{"material"}},
		{"option that does not exist", map[string]any{"diameter_mm": 6.0, "thread": "left"}, []string{"thread"}},
		{"made-up attribute", map[string]any{"diameter_mm": 6.0, "color": "red"}, []string{"color"}},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := ValidateAttributes(schema, c.attributes)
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

func TestValidateAttributesRequiredTextCannotBeBlank(t *testing.T) {
	schema := []Field{{Key: "standard", Type: TypeText, Required: true}}
	got := ValidateAttributes(schema, map[string]any{"standard": "   "})
	if got["standard"] != "required" {
		t.Fatalf("a blank required text should be 'required', got %v", got)
	}
}

func TestValidateSchema(t *testing.T) {
	cases := []struct {
		name     string
		fields   []Field
		problems map[string]string // exact problems expected
	}{
		{
			name: "a fasteners template",
			fields: []Field{
				{Key: "diameter_mm", Label: "Diameter", Type: TypeNumber, Unit: "mm", Required: true},
				{Key: "length_mm", Label: "Length", Type: TypeNumber, Unit: "mm"},
				{Key: "head", Label: "Head", Type: TypeOption, Options: []string{"hex", "allen"}},
				{Key: "standard", Label: "Standard", Type: TypeText},
			},
			problems: map[string]string{},
		},
		{
			name:     "an empty template is allowed",
			fields:   []Field{},
			problems: map[string]string{},
		},
		{
			name: "bad keys",
			fields: []Field{
				{Key: "", Label: "A", Type: TypeText},
				{Key: "Diameter", Label: "B", Type: TypeText},
				{Key: "6mm", Label: "C", Type: TypeText},
				{Key: "with space", Label: "D", Type: TypeText},
			},
			problems: map[string]string{
				"attribute_schema.0.key": "required",
				"attribute_schema.1.key": "invalid_attribute_key",
				"attribute_schema.2.key": "invalid_attribute_key",
				"attribute_schema.3.key": "invalid_attribute_key",
			},
		},
		{
			name: "duplicate key",
			fields: []Field{
				{Key: "length", Label: "Length", Type: TypeNumber},
				{Key: "length", Label: "Length again", Type: TypeNumber},
			},
			problems: map[string]string{"attribute_schema.1.key": "duplicate_attribute_key"},
		},
		{
			name:     "missing label and unknown type",
			fields:   []Field{{Key: "color", Label: "  ", Type: "colour"}},
			problems: map[string]string{"attribute_schema.0.label": "required", "attribute_schema.0.type": "invalid_field_type"},
		},
		{
			name:     "an option field without options",
			fields:   []Field{{Key: "head", Label: "Head", Type: TypeOption, Options: []string{" ", ""}}},
			problems: map[string]string{"attribute_schema.0.options": "options_required"},
		},
		{
			name:     "repeated option",
			fields:   []Field{{Key: "head", Label: "Head", Type: TypeOption, Options: []string{"hex", " hex "}}},
			problems: map[string]string{"attribute_schema.0.options": "duplicate_option"},
		},
		{
			name: "unit and options where they do not belong",
			fields: []Field{
				{Key: "material", Label: "Material", Type: TypeText, Unit: "mm"},
				{Key: "notes", Label: "Notes", Type: TypeText, Options: []string{"a"}},
			},
			problems: map[string]string{
				"attribute_schema.0.unit":    "unit_only_for_number",
				"attribute_schema.1.options": "options_only_for_option",
			},
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, got := ValidateSchema(c.fields)
			if len(got) != len(c.problems) {
				t.Fatalf("expected %v, got %v", c.problems, got)
			}
			for key, want := range c.problems {
				if got[key] != want {
					t.Errorf("%s: expected %q, got %q (all: %v)", key, want, got[key], got)
				}
			}
		})
	}
}

func TestValidateSchemaCleansSpaces(t *testing.T) {
	clean, problems := ValidateSchema([]Field{
		{Key: " head ", Label: " Head ", Type: TypeOption, Options: []string{" hex ", "", "allen"}},
	})
	if len(problems) > 0 {
		t.Fatalf("unexpected problems: %v", problems)
	}
	f := clean[0]
	if f.Key != "head" || f.Label != "Head" || len(f.Options) != 2 || f.Options[0] != "hex" {
		t.Fatalf("the field was not cleaned: %+v", f)
	}
}

func TestValidateSchemaTooManyFields(t *testing.T) {
	fields := make([]Field, maxFields+1)
	_, problems := ValidateSchema(fields)
	if problems["attribute_schema"] != "too_many_fields" {
		t.Fatalf("expected too_many_fields, got %v", problems)
	}
}
