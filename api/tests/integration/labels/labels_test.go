package labels_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/labels"
)

func TestRepoSelections(t *testing.T) {
	e := newDBEnv(t)
	ctx := context.Background()

	t.Run("chosen products, in alphabetical order", func(t *testing.T) {
		got, err := e.repo.Products(ctx, e.org, labels.Selection{ProductIDs: []uuid.UUID{e.screw, e.glove}}, 10)
		if err != nil {
			t.Fatal(err)
		}
		if s := skus(got); len(s) != 2 || s[0] != "GLV-L" || s[1] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
		if got[0].Location != nil {
			t.Fatal("without a site there is no location")
		}
	})

	t.Run("a category", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, labels.Selection{CategoryID: &e.category}, 10)
		if s := skus(got); len(s) != 2 || s[0] != "NUT-M6" || s[1] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
	})

	t.Run("a site brings only its products, with their location", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, labels.Selection{SiteID: &e.siteA}, 10)
		if len(got) != 1 || got[0].SKU != "TOR-M6" || got[0].Location == nil || *got[0].Location != "C0706" {
			t.Fatalf("got %+v", got)
		}
	})

	t.Run("category and site together", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, labels.Selection{CategoryID: &e.category, SiteID: &e.siteB}, 10)
		if s := skus(got); len(s) != 1 || s[0] != "TOR-M6" {
			t.Fatalf("got %v", s)
		}
	})

	t.Run("another organization's product is never returned", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, labels.Selection{ProductIDs: []uuid.UUID{e.foreignProduct}}, 10)
		if len(got) != 0 {
			t.Fatalf("got %v", skus(got))
		}
	})

	t.Run("limit", func(t *testing.T) {
		got, _ := e.repo.Products(ctx, e.org, labels.Selection{CategoryID: &e.category}, 1)
		if len(got) != 1 {
			t.Fatalf("got %d", len(got))
		}
	})
}

func TestLabelsEndToEnd(t *testing.T) {
	e := newDBEnv(t)
	mux := http.NewServeMux()
	labels.NewHandler(labels.NewService(e.repo, "https://app.trazo.test")).Register(mux)

	get := func(org uuid.UUID, query string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/labels?"+query, nil)
		req = req.WithContext(auth.WithSession(req.Context(), auth.Session{OrgID: org}))
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}

	if rec := get(e.org, "site_id="+e.siteB.String()); rec.Code != http.StatusOK || rec.Header().Get("X-Label-Count") != "2" {
		t.Fatalf("site B: status %d, %s labels", rec.Code, rec.Header().Get("X-Label-Count"))
	}
	// The other organization asks for our product: as if it did not exist.
	if rec := get(e.other, "products="+e.screw.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("other organization: status %d", rec.Code)
	}
	// Our site seen from the other organization: nothing to print.
	if rec := get(e.other, "site_id="+e.siteA.String()); rec.Code != http.StatusNotFound {
		t.Fatalf("other organization's site: status %d", rec.Code)
	}
}
