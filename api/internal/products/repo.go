// Data access for the products module.
//
// The repo wraps the functions sqlc generates (package sqlcdb) and does two
// translations:
//  1. From sqlc structs to the module's structs (Product, StockLevel).
//  2. From Postgres errors to the module's errors (ErrNotFound,
//     ErrDuplicateSKU...). That way the service needs to know nothing about pgx.
package products

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kev289/trazo/api/internal/categories"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo saves and reads products in Postgres.
type Repo struct {
	q *sqlcdb.Queries
}

func NewRepo(q *sqlcdb.Queries) *Repo {
	return &Repo{q: q}
}

func (r *Repo) Create(ctx context.Context, orgID uuid.UUID, in ProductInput) (Product, error) {
	row, err := r.q.CreateProduct(ctx, sqlcdb.CreateProductParams{
		OrgID:       orgID,
		CategoryID:  in.CategoryID,
		Sku:         in.SKU,
		Name:        in.Name,
		Unit:        in.Unit,
		Attributes:  in.Attributes,
		MinStock:    in.MinStock,
		TargetStock: in.TargetStock,
		Supplier:    in.Supplier,
		Barcode:     in.Barcode,
	})
	if err != nil {
		return Product{}, translateError(err)
	}
	return toProduct(row), nil
}

func (r *Repo) Get(ctx context.Context, orgID, id uuid.UUID) (Product, error) {
	row, err := r.q.GetProduct(ctx, sqlcdb.GetProductParams{OrgID: orgID, ID: id})
	if err != nil {
		return Product{}, translateError(err)
	}
	return toProduct(row), nil
}

func (r *Repo) GetByCode(ctx context.Context, orgID uuid.UUID, code string) (Product, error) {
	row, err := r.q.GetProductByCode(ctx, sqlcdb.GetProductByCodeParams{OrgID: orgID, Code: code})
	if err != nil {
		return Product{}, translateError(err)
	}
	return toProduct(row), nil
}

func (r *Repo) List(ctx context.Context, orgID uuid.UUID, f ListFilter, limit, offset int32) ([]ListItem, error) {
	rows, err := r.q.ListProducts(ctx, sqlcdb.ListProductsParams{
		OrgID:      orgID,
		SiteID:     f.SiteID,
		CategoryID: f.CategoryID,
		StockState: optionalText(f.StockState),
		RowLimit:   limit,
		RowOffset:  offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		// The row has the same columns as a product plus two more, so it
		// converts to sqlcdb.Product after dropping them.
		items = append(items, listItem(sqlcdb.Product{
			ID: row.ID, OrgID: row.OrgID, CategoryID: row.CategoryID, Sku: row.Sku, Name: row.Name,
			Unit: row.Unit, Attributes: row.Attributes, MinStock: row.MinStock, TargetStock: row.TargetStock,
			Supplier: row.Supplier, Barcode: row.Barcode, CreatedAt: row.CreatedAt,
		}, row.Stock, row.StockState))
	}
	return items, nil
}

func (r *Repo) Search(ctx context.Context, orgID uuid.UUID, f ListFilter, limit, offset int32) ([]ListItem, error) {
	rows, err := r.q.SearchProducts(ctx, sqlcdb.SearchProductsParams{
		OrgID:      orgID,
		Q:          f.Q,
		SiteID:     f.SiteID,
		CategoryID: f.CategoryID,
		StockState: optionalText(f.StockState),
		RowLimit:   limit,
		RowOffset:  offset,
	})
	if err != nil {
		return nil, err
	}
	items := make([]ListItem, 0, len(rows))
	for _, row := range rows {
		items = append(items, listItem(sqlcdb.Product{
			ID: row.ID, OrgID: row.OrgID, CategoryID: row.CategoryID, Sku: row.Sku, Name: row.Name,
			Unit: row.Unit, Attributes: row.Attributes, MinStock: row.MinStock, TargetStock: row.TargetStock,
			Supplier: row.Supplier, Barcode: row.Barcode, CreatedAt: row.CreatedAt,
		}, row.Stock, row.StockState))
	}
	return items, nil
}

// FillStockBySite adds to each item its stock at every active site, with one
// query for the whole page.
func (r *Repo) FillStockBySite(ctx context.Context, orgID uuid.UUID, items []ListItem) error {
	if len(items) == 0 {
		return nil
	}
	ids := make([]uuid.UUID, len(items))
	index := make(map[uuid.UUID]int, len(items))
	for i, item := range items {
		ids[i] = item.ID
		index[item.ID] = i
	}
	rows, err := r.q.ProductsStockBySite(ctx, sqlcdb.ProductsStockBySiteParams{OrgID: orgID, ProductIds: ids})
	if err != nil {
		return err
	}
	for _, row := range rows {
		i := index[row.ProductID]
		items[i].StockBySite = append(items[i].StockBySite, SiteStock{
			SiteID: row.SiteID, SiteName: row.SiteName, Quantity: row.Quantity,
		})
	}
	return nil
}

// CheckSite returns ErrSiteNotFound if the site is not one of the
// organization's. An inactive site is fine: its stock just counts as none.
func (r *Repo) CheckSite(ctx context.Context, orgID, siteID uuid.UUID) error {
	_, err := r.q.SiteActive(ctx, sqlcdb.SiteActiveParams{OrgID: orgID, ID: siteID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSiteNotFound
	}
	return err
}

func listItem(row sqlcdb.Product, stock float64, state string) ListItem {
	// An empty slice and not nil, so the JSON is [] and not null.
	return ListItem{Product: toProduct(row), Stock: stock, StockState: state, StockBySite: []SiteStock{}}
}

// optionalText turns "" into nil (a NULL parameter: "no filter").
func optionalText(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (r *Repo) Update(ctx context.Context, orgID, id uuid.UUID, in ProductInput) (Product, error) {
	row, err := r.q.UpdateProduct(ctx, sqlcdb.UpdateProductParams{
		OrgID:       orgID,
		ID:          id,
		CategoryID:  in.CategoryID,
		Sku:         in.SKU,
		Name:        in.Name,
		Unit:        in.Unit,
		Attributes:  in.Attributes,
		MinStock:    in.MinStock,
		TargetStock: in.TargetStock,
		Supplier:    in.Supplier,
		Barcode:     in.Barcode,
	})
	if err != nil {
		return Product{}, translateError(err)
	}
	return toProduct(row), nil
}

func (r *Repo) StockLevels(ctx context.Context, orgID, productID uuid.UUID) ([]StockLevel, error) {
	rows, err := r.q.ProductStockLevels(ctx, sqlcdb.ProductStockLevelsParams{OrgID: orgID, ProductID: productID})
	if err != nil {
		return nil, err
	}
	// make with length 0 (and not "var levels []StockLevel") so the JSON is []
	// and not null when there is no stock.
	levels := make([]StockLevel, 0, len(rows))
	for _, row := range rows {
		levels = append(levels, StockLevel{
			SiteID:       row.SiteID,
			SiteName:     row.SiteName,
			Quantity:     row.Quantity,
			Location:     row.Location,
			UpdatedAt:    row.UpdatedAt,
			SiteMinStock: row.SiteMinStock,
			MinStock:     row.MinStock,
		})
	}
	return levels, nil
}

// SetSiteMinStock sets (min != nil) or clears (min == nil) the minimum of a
// product at one site. The product must belong to the organization; the site
// must belong to it too and, to set a minimum, be active.
func (r *Repo) SetSiteMinStock(ctx context.Context, orgID, productID, siteID uuid.UUID, min *float64) error {
	if _, err := r.Get(ctx, orgID, productID); err != nil {
		return err
	}
	active, err := r.q.SiteActive(ctx, sqlcdb.SiteActiveParams{OrgID: orgID, ID: siteID})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSiteNotFound
	}
	if err != nil {
		return err
	}

	if min == nil {
		return r.q.ClearSiteMinStock(ctx, sqlcdb.ClearSiteMinStockParams{OrgID: orgID, ProductID: productID, SiteID: siteID})
	}
	if !active {
		return ErrSiteInactive
	}
	_, err = r.q.SetSiteMinStock(ctx, sqlcdb.SetSiteMinStockParams{
		OrgID:       orgID,
		ProductID:   productID,
		SiteID:      siteID,
		MinQuantity: min,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		// The site was deactivated right after the check above.
		return ErrSiteInactive
	}
	return err
}

func (r *Repo) CategorySchema(ctx context.Context, orgID, categoryID uuid.UUID) ([]categories.Field, error) {
	raw, err := r.q.GetCategorySchema(ctx, sqlcdb.GetCategorySchemaParams{OrgID: orgID, ID: categoryID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCategoryNotFound
	}
	if err != nil {
		return nil, err
	}
	var schema []categories.Field
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}
	return schema, nil
}

// Postgres error codes we care about.
// Full list: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	codeUniqueViolation     = "23505" // unique_violation
	codeForeignKeyViolation = "23503" // foreign_key_violation
)

// translateError turns pgx/Postgres errors into the module's errors.
// If it does not recognize the error, it returns it as is (the handler responds 500).
func translateError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case codeUniqueViolation:
			// Postgres says which constraint failed. Postgres made up these
			// names by itself, from UNIQUE (org_id, sku) and
			// UNIQUE (org_id, barcode) in the migration.
			switch pgErr.ConstraintName {
			case "products_org_id_sku_key":
				return ErrDuplicateSKU
			case "products_org_id_barcode_key":
				return ErrDuplicateBarcode
			}
		case codeForeignKeyViolation:
			// The service already checks that the category exists, but if
			// someone deletes it right in between, the database still protects us.
			return ErrCategoryNotFound
		}
	}
	return err
}

func toProduct(row sqlcdb.Product) Product {
	return Product{
		ID:          row.ID,
		CategoryID:  row.CategoryID,
		SKU:         row.Sku,
		Name:        row.Name,
		Unit:        row.Unit,
		Attributes:  json.RawMessage(row.Attributes),
		MinStock:    row.MinStock,
		TargetStock: row.TargetStock,
		Supplier:    row.Supplier,
		Barcode:     row.Barcode,
		CreatedAt:   row.CreatedAt,
	}
}
