// Business rules of the categories module.
//
// A category is a product type ("Fasteners", "Stationery") with a template of
// attributes: the fields its products ask for (diameter, length, head...).
// The template is stored as jsonb in categories.attribute_schema and each
// product stores its values in products.attributes (see schema.go).
//
// Two rules protect the catalog:
//  1. A template is validated before it is saved (ValidateSchema).
//  2. A new template must still fit every product that already uses the
//     category. If it would leave a product with a missing required value or
//     an attribute that no longer exists, it is rejected with
//     *SchemaConflictError, so nobody breaks the catalog by editing a template.
package categories

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

var (
	ErrNotFound      = errors.New("category not found")
	ErrDuplicateName = errors.New("a category with that name already exists")
	ErrInUse         = errors.New("the category has products; move them to another category first")
)

// ValidationError gathers every invalid field at once. The values are problem
// codes that the frontend translates ("required", "duplicate_attribute_key"...).
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("invalid input: %v", e.Fields)
}

// SchemaConflictError says the new template does not fit the products that
// already use the category. Fields holds, per attribute key, the first problem
// found ({"diameter_mm": "required"}), and Products how many products fail.
type SchemaConflictError struct {
	Products int
	Fields   map[string]string
}

func (e *SchemaConflictError) Error() string {
	return fmt.Sprintf("the new template does not fit %d product(s): %v", e.Products, e.Fields)
}

// Category is how a category looks outside the database.
type Category struct {
	ID              uuid.UUID `json:"id"`
	Name            string    `json:"name"`
	AttributeSchema []Field   `json:"attribute_schema"`
	ProductCount    int64     `json:"product_count"`
	CreatedAt       time.Time `json:"created_at"`
}

// CategoryInput is what POST and PUT receive.
type CategoryInput struct {
	Name            string  `json:"name"`
	AttributeSchema []Field `json:"attribute_schema"`
}

// store is what the service needs from the database. It is an interface (and
// not *Repo directly) so service_test.go can use a fake one in memory.
type store interface {
	List(ctx context.Context, orgID uuid.UUID) ([]Category, error)
	Get(ctx context.Context, orgID, id uuid.UUID) (Category, error)
	Create(ctx context.Context, orgID uuid.UUID, in CategoryInput) (Category, error)
	// Update locks the category, calls check with the attributes of its
	// products and only saves if check returns nil, all in one transaction.
	Update(ctx context.Context, orgID, id uuid.UUID, in CategoryInput, check func(products []map[string]any) error) (Category, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
}

type Service struct {
	repo store
}

func NewService(repo store) *Service {
	return &Service{repo: repo}
}

func (s *Service) List(ctx context.Context, orgID uuid.UUID) ([]Category, error) {
	return s.repo.List(ctx, orgID)
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (Category, error) {
	return s.repo.Get(ctx, orgID, id)
}

func (s *Service) Create(ctx context.Context, orgID uuid.UUID, in CategoryInput) (Category, error) {
	in, err := validate(in)
	if err != nil {
		return Category{}, err
	}
	return s.repo.Create(ctx, orgID, in)
}

// Update replaces the name and the template. Before saving, every product of
// the category is checked against the new template (inside the same
// transaction, with the category locked).
func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, in CategoryInput) (Category, error) {
	in, err := validate(in)
	if err != nil {
		return Category{}, err
	}
	return s.repo.Update(ctx, orgID, id, in, func(products []map[string]any) error {
		return checkProducts(in.AttributeSchema, products)
	})
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return s.repo.Delete(ctx, orgID, id)
}

// checkProducts runs ValidateAttributes on every product. It returns nil if
// all of them fit, or a *SchemaConflictError with the count and the problems.
func checkProducts(schema []Field, products []map[string]any) error {
	conflict := &SchemaConflictError{Fields: map[string]string{}}
	for _, attributes := range products {
		problems := ValidateAttributes(schema, attributes)
		if len(problems) == 0 {
			continue
		}
		conflict.Products++
		for key, problem := range problems {
			if _, seen := conflict.Fields[key]; !seen {
				conflict.Fields[key] = problem
			}
		}
	}
	if conflict.Products > 0 {
		return conflict
	}
	return nil
}

func validate(in CategoryInput) (CategoryInput, error) {
	fields := map[string]string{}

	in.Name = strings.TrimSpace(in.Name)
	switch {
	case in.Name == "":
		fields["name"] = "required"
	case len([]rune(in.Name)) > maxNameLength:
		fields["name"] = "too_long"
	}

	// A missing template is an empty one: a category can have no attributes
	// ("Stationery" may not need any).
	if in.AttributeSchema == nil {
		in.AttributeSchema = []Field{}
	}
	clean, problems := ValidateSchema(in.AttributeSchema)
	for key, problem := range problems {
		fields[key] = problem
	}
	in.AttributeSchema = clean

	if len(fields) > 0 {
		return in, &ValidationError{Fields: fields}
	}
	return in, nil
}
