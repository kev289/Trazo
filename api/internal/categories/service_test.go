package categories

import (
	"errors"
	"testing"
)

// checkProducts is the rule "a new template must fit the products that
// already use the category". It is pure, so it is tested without a database.
func TestCheckProducts(t *testing.T) {
	schema := []Field{
		{Key: "diameter_mm", Type: TypeNumber, Required: true},
		{Key: "head", Type: TypeOption, Options: []string{"hex"}},
	}
	products := []map[string]any{
		{"diameter_mm": 6.0, "head": "hex"},
		{"diameter_mm": 8.0, "head": "allen"}, // option removed
		{"head": "hex"},                       // missing a required value
		{"diameter_mm": 3.0, "color": "red"},  // attribute no longer in the template
	}

	err := checkProducts(schema, products)
	var conflict *SchemaConflictError
	if !errors.As(err, &conflict) {
		t.Fatalf("expected a SchemaConflictError, got %v", err)
	}
	if conflict.Products != 3 {
		t.Errorf("expected 3 broken products, got %d", conflict.Products)
	}
	want := map[string]string{"head": "invalid_option", "diameter_mm": "required", "color": "unknown_attribute"}
	for key, problem := range want {
		if conflict.Fields[key] != problem {
			t.Errorf("%s: expected %q, got %q", key, problem, conflict.Fields[key])
		}
	}

	if err := checkProducts(schema, products[:1]); err != nil {
		t.Errorf("a product that fits should pass, got %v", err)
	}
	if err := checkProducts(schema, nil); err != nil {
		t.Errorf("no products should pass, got %v", err)
	}
}

func TestValidateCategoryName(t *testing.T) {
	if _, err := validate(CategoryInput{Name: "  "}); err == nil {
		t.Error("an empty name should fail")
	}
	in, err := validate(CategoryInput{Name: " Fasteners "})
	if err != nil {
		t.Fatal(err)
	}
	if in.Name != "Fasteners" || in.AttributeSchema == nil {
		t.Errorf("expected a clean name and an empty template, got %+v", in)
	}
}
