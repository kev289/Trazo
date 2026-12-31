// Package labels prints product labels: a QR with the product's link, a
// Code 128 barcode of its SKU and the name in plain text.
//
// The module has the usual three layers, plus the renderers:
//
//	handler.go  HTTP: reads what to print and how, answers with the file
//	service.go  rules: what can be chosen, how many, the link of each label
//	repo.go     the products to print, with sqlc
//	render.go   the Renderer interface; pdf.go is the only one for now
package labels

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// MaxLabels caps one request: 500 labels are 50 sheets of the big layout.
// Generating them takes well under a second, but nobody needs more at once.
const MaxLabels = 500

var (
	ErrNoSelection    = errors.New("choose products, a category or a site")
	ErrMixedSelection = errors.New("a list of products cannot be combined with a category or a site")
	ErrTooMany        = errors.New("too many labels in one request")
	ErrNothingToPrint = errors.New("no product matches the selection")
	ErrMissing        = errors.New("some of the products do not exist")
)

// Selection says what to print. Category and site can go together (the
// screws of the north plant); a list of products goes alone.
type Selection struct {
	ProductIDs []uuid.UUID
	CategoryID *uuid.UUID
	SiteID     *uuid.UUID
}

// Item is a product as the repo returns it.
type Item struct {
	ID       uuid.UUID
	SKU      string
	Name     string
	Location *string // only when the selection has a site
}

// Label is everything printed on one label.
type Label struct {
	ProductID uuid.UUID
	SKU       string  // text and Code 128
	Name      string  // text
	Location  *string // text, if there is one
	URL       string  // QR
}

// Store is what the service needs from the database. It is an interface so
// the rules can be tested with a fake one, without Postgres.
type Store interface {
	Products(ctx context.Context, orgID uuid.UUID, sel Selection, limit int) ([]Item, error)
}

type Service struct {
	store  Store
	appURL string
}

// NewService takes the app's public address (TRAZO_APP_URL), which goes in
// every QR.
func NewService(store Store, appURL string) *Service {
	return &Service{store: store, appURL: strings.TrimRight(appURL, "/")}
}

// Labels returns the labels of the selection, in alphabetical order.
func (s *Service) Labels(ctx context.Context, orgID uuid.UUID, sel Selection) ([]Label, error) {
	sel.ProductIDs = unique(sel.ProductIDs)
	hasList := len(sel.ProductIDs) > 0

	switch {
	case !hasList && sel.CategoryID == nil && sel.SiteID == nil:
		return nil, ErrNoSelection
	case hasList && (sel.CategoryID != nil || sel.SiteID != nil):
		return nil, ErrMixedSelection
	case len(sel.ProductIDs) > MaxLabels:
		return nil, ErrTooMany
	}

	// One more than the cap: if it comes back, the selection is too big.
	items, err := s.store.Products(ctx, orgID, sel, MaxLabels+1)
	if err != nil {
		return nil, err
	}
	switch {
	case len(items) > MaxLabels:
		return nil, ErrTooMany
	case hasList && len(items) < len(sel.ProductIDs):
		// An id that is not there (or belongs to another organization).
		return nil, ErrMissing
	case len(items) == 0:
		return nil, ErrNothingToPrint
	}

	labels := make([]Label, len(items))
	for i, it := range items {
		labels[i] = Label{
			ProductID: it.ID,
			SKU:       it.SKU,
			Name:      it.Name,
			Location:  it.Location,
			URL:       ProductURL(s.appURL, it.ID),
		}
	}
	return labels, nil
}

// ProductURL is the link inside a product's QR: <app>/q/<id>.
//
// /q/ is a route of its own, not /products/<id>, because a printed label lasts
// for years: the app's pages can move, and /q/ only has to keep redirecting.
// It uses the id and not the SKU because a SKU can be edited and the id never
// changes.
func ProductURL(appURL string, id uuid.UUID) string {
	return strings.TrimRight(appURL, "/") + "/q/" + id.String()
}

// unique removes repeated ids and keeps the order.
func unique(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := ids[:0:0]
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}
