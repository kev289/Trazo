// Data access for the categories module.
package categories

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo receives the pool (and not only the queries) because updating a
// template is a transaction.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID) ([]Category, error) {
	rows, err := r.q.ListCategories(ctx, orgID)
	if err != nil {
		return nil, err
	}
	categories := make([]Category, 0, len(rows))
	for _, row := range rows {
		c, err := toCategory(row.ID, row.Name, row.AttributeSchema, row.ProductCount, row.CreatedAt)
		if err != nil {
			return nil, err
		}
		categories = append(categories, c)
	}
	return categories, nil
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (Category, error) {
	row, err := r.q.GetCategory(ctx, sqlcdb.GetCategoryParams{OrgID: orgID, ID: id})
	if err != nil {
		return Category{}, translateError(err)
	}
	return toCategory(row.ID, row.Name, row.AttributeSchema, row.ProductCount, row.CreatedAt)
}

func (r *Repo) Create(ctx context.Context, orgID uuid.UUID, in CategoryInput) (Category, error) {
	schema, err := json.Marshal(in.AttributeSchema)
	if err != nil {
		return Category{}, err
	}
	row, err := r.q.CreateCategory(ctx, sqlcdb.CreateCategoryParams{OrgID: orgID, Name: in.Name, AttributeSchema: schema})
	if err != nil {
		return Category{}, translateError(err)
	}
	return toCategory(row.ID, row.Name, row.AttributeSchema, 0, row.CreatedAt)
}

func (r *Repo) Update(ctx context.Context, orgID, id uuid.UUID, in CategoryInput, check func([]map[string]any) error) (Category, error) {
	schema, err := json.Marshal(in.AttributeSchema)
	if err != nil {
		return Category{}, err
	}

	var saved Category
	err = db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)

		// 1. Lock the category: two admins editing it at once wait for each other.
		if _, err := q.LockCategory(ctx, sqlcdb.LockCategoryParams{OrgID: orgID, ID: id}); err != nil {
			return translateError(err)
		}

		// 2. Check the products that use it against the new template.
		rows, err := q.CategoryProductAttributes(ctx, sqlcdb.CategoryProductAttributesParams{OrgID: orgID, CategoryID: &id})
		if err != nil {
			return err
		}
		products := make([]map[string]any, 0, len(rows))
		for _, row := range rows {
			var attributes map[string]any
			if err := json.Unmarshal(row.Attributes, &attributes); err != nil {
				return fmt.Errorf("reading the attributes of product %s: %w", row.ID, err)
			}
			products = append(products, attributes)
		}
		if err := check(products); err != nil {
			return err
		}

		// 3. Save.
		row, err := q.UpdateCategory(ctx, sqlcdb.UpdateCategoryParams{OrgID: orgID, ID: id, Name: in.Name, AttributeSchema: schema})
		if err != nil {
			return translateError(err)
		}
		saved, err = toCategory(row.ID, row.Name, row.AttributeSchema, int64(len(rows)), row.CreatedAt)
		return err
	})
	return saved, err
}

func (r *Repo) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	n, err := r.q.DeleteCategory(ctx, sqlcdb.DeleteCategoryParams{OrgID: orgID, ID: id})
	if err != nil {
		return translateError(err)
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// translateError turns Postgres errors into the module's errors.
func translateError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "categories_org_id_name_key":
			return ErrDuplicateName
		case pgErr.Code == "23503":
			// A product still points to the category (products_org_id_category_id_fkey).
			return ErrInUse
		}
	}
	return err
}

func toCategory(id uuid.UUID, name string, rawSchema []byte, productCount int64, createdAt time.Time) (Category, error) {
	schema := []Field{}
	if err := json.Unmarshal(rawSchema, &schema); err != nil {
		return Category{}, fmt.Errorf("reading the template of category %s: %w", id, err)
	}
	return Category{ID: id, Name: name, AttributeSchema: schema, ProductCount: productCount, CreatedAt: createdAt}, nil
}
