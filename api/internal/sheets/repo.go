package sheets

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// ErrConflict: between the check and the write, someone created a product
// with one of the file's codes. Nothing was written; checking again shows it.
var ErrConflict = errors.New("a code of the file was taken while importing")

type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// catalog reads the categories, the active sites and which of the file's
// codes are taken.
func (r *Repo) catalog(ctx context.Context, orgID uuid.UUID, skus, barcodes []string) (catalog, error) {
	c := catalog{
		categories: map[string]categoryInfo{}, sites: map[string]uuid.UUID{}, siteIDs: map[uuid.UUID]bool{},
		takenSKUs: map[string]bool{}, takenCodes: map[string]bool{},
	}
	cats, err := r.q.SheetCategories(ctx, orgID)
	if err != nil {
		return c, err
	}
	for _, cat := range cats {
		c.categories[normalize(cat.Name)] = categoryInfo{ID: cat.ID, Name: cat.Name, Schema: parseSchema(cat.AttributeSchema)}
	}
	sites, err := r.q.SheetSites(ctx, orgID)
	if err != nil {
		return c, err
	}
	for _, s := range sites {
		c.sites[normalize(s.Name)] = s.ID
		c.siteIDs[s.ID] = true
	}
	taken, err := r.q.SheetTakenCodes(ctx, sqlcdb.SheetTakenCodesParams{OrgID: orgID, Skus: skus, Barcodes: barcodes})
	if err != nil {
		return c, err
	}
	for _, t := range taken {
		c.takenSKUs[strings.ToLower(t.Sku)] = true
		if t.Barcode != nil {
			c.takenCodes[*t.Barcode] = true
		}
	}
	return c, nil
}

// apply writes the plan in one transaction: the new categories, the
// products, the stock rows with their locations and the opening stock as
// "in" movements. It returns the movements to announce after the commit.
func (r *Repo) apply(ctx context.Context, orgID, userID uuid.UUID, p plan) ([]movements.Result, error) {
	var recorded []movements.Result
	err := db.InTx(ctx, r.pool, func(tx pgx.Tx) error {
		q := r.q.WithTx(tx)

		categoryIDs := map[string]uuid.UUID{}
		for _, name := range p.newCategories {
			cat, err := q.CreateCategory(ctx, sqlcdb.CreateCategoryParams{OrgID: orgID, Name: name, AttributeSchema: []byte("[]")})
			if err != nil {
				return translate(err)
			}
			categoryIDs[normalize(name)] = cat.ID
		}

		var rows []movements.Row
		type location struct {
			product, site uuid.UUID
			at            *string
		}
		var locations []location
		for _, prod := range p.products {
			categoryID := prod.CategoryID
			if prod.CategoryName != "" {
				id := categoryIDs[normalize(prod.CategoryName)]
				categoryID = &id
			}
			created, err := q.CreateProduct(ctx, sqlcdb.CreateProductParams{
				OrgID: orgID, CategoryID: categoryID, Sku: prod.SKU, Name: prod.Name, Unit: prod.Unit,
				Attributes: []byte("{}"), MinStock: prod.MinStock, TargetStock: prod.TargetStock,
				Supplier: prod.Supplier, Barcode: prod.Barcode,
			})
			if err != nil {
				return translate(err)
			}
			for _, s := range prod.Stock {
				if s.Quantity > 0 {
					rows = append(rows, movements.Row{
						ProductID: created.ID, SiteID: s.SiteID, UserID: userID,
						Type: movements.TypeIn, Quantity: s.Quantity, IdempotencyKey: "import-" + uuid.NewString(),
					})
				}
				if s.Location != nil || s.Quantity == 0 {
					locations = append(locations, location{created.ID, s.SiteID, s.Location})
				}
			}
		}

		if len(rows) > 0 {
			var err error
			recorded, err = movements.RecordInTx(ctx, tx, orgID, rows)
			if err != nil {
				return err
			}
		}
		for _, l := range locations {
			if err := q.SheetEnsureStockLevel(ctx, sqlcdb.SheetEnsureStockLevelParams{OrgID: orgID, ProductID: l.product, SiteID: l.site}); err != nil {
				return err
			}
			if l.at != nil {
				if err := q.SetStockLocation(ctx, sqlcdb.SetStockLocationParams{OrgID: orgID, ProductID: l.product, SiteID: l.site, Location: l.at}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	return recorded, err
}

func translate(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrConflict
	}
	return err
}
