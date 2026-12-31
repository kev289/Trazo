package labels

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// fakeStore answers with fixed products and remembers what it was asked.
type fakeStore struct {
	items []Item
	got   Selection
	limit int
}

func (f *fakeStore) Products(_ context.Context, _ uuid.UUID, sel Selection, limit int) ([]Item, error) {
	f.got, f.limit = sel, limit
	return f.items, nil
}

func items(n int) []Item {
	out := make([]Item, n)
	for i := range out {
		out[i] = Item{ID: uuid.New(), SKU: "SKU", Name: "Product"}
	}
	return out
}

func TestLabelsSelectionRules(t *testing.T) {
	id := uuid.New()
	cases := []struct {
		name string
		sel  Selection
		want error
	}{
		{"nothing chosen", Selection{}, ErrNoSelection},
		{"list and category", Selection{ProductIDs: []uuid.UUID{id}, CategoryID: &id}, ErrMixedSelection},
		{"list and site", Selection{ProductIDs: []uuid.UUID{id}, SiteID: &id}, ErrMixedSelection},
		{"category and site together", Selection{CategoryID: &id, SiteID: &id}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc := NewService(&fakeStore{items: items(1)}, "https://app.trazo.test")
			_, err := svc.Labels(context.Background(), uuid.New(), tc.sel)
			if !errors.Is(err, tc.want) {
				t.Fatalf("error %v, expected %v", err, tc.want)
			}
		})
	}
}

func TestLabelsRemovesRepeatedIDs(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	store := &fakeStore{items: []Item{{ID: a}, {ID: b}}}
	svc := NewService(store, "https://app.trazo.test")

	if _, err := svc.Labels(context.Background(), uuid.New(), Selection{ProductIDs: []uuid.UUID{a, b, a}}); err != nil {
		t.Fatal(err)
	}
	if len(store.got.ProductIDs) != 2 {
		t.Fatalf("the store got %d ids, expected 2", len(store.got.ProductIDs))
	}
}

func TestLabelsMissingProduct(t *testing.T) {
	store := &fakeStore{items: items(1)}
	svc := NewService(store, "https://app.trazo.test")
	_, err := svc.Labels(context.Background(), uuid.New(), Selection{ProductIDs: []uuid.UUID{uuid.New(), uuid.New()}})
	if !errors.Is(err, ErrMissing) {
		t.Fatalf("error %v, expected ErrMissing", err)
	}
}

func TestLabelsLimits(t *testing.T) {
	site := uuid.New()

	t.Run("empty", func(t *testing.T) {
		svc := NewService(&fakeStore{}, "https://app.trazo.test")
		if _, err := svc.Labels(context.Background(), uuid.New(), Selection{SiteID: &site}); !errors.Is(err, ErrNothingToPrint) {
			t.Fatalf("error %v, expected ErrNothingToPrint", err)
		}
	})

	t.Run("asks one more than the cap and rejects it", func(t *testing.T) {
		store := &fakeStore{items: items(MaxLabels + 1)}
		svc := NewService(store, "https://app.trazo.test")
		_, err := svc.Labels(context.Background(), uuid.New(), Selection{SiteID: &site})
		if !errors.Is(err, ErrTooMany) {
			t.Fatalf("error %v, expected ErrTooMany", err)
		}
		if store.limit != MaxLabels+1 {
			t.Fatalf("limit %d, expected %d", store.limit, MaxLabels+1)
		}
	})

	t.Run("exactly the cap is fine", func(t *testing.T) {
		svc := NewService(&fakeStore{items: items(MaxLabels)}, "https://app.trazo.test")
		got, err := svc.Labels(context.Background(), uuid.New(), Selection{SiteID: &site})
		if err != nil || len(got) != MaxLabels {
			t.Fatalf("got %d labels, error %v", len(got), err)
		}
	})
}

func TestProductURL(t *testing.T) {
	id := uuid.MustParse("33333333-3333-4333-8333-333333333333")
	for _, base := range []string{"https://app.trazo.test", "https://app.trazo.test/"} {
		got := ProductURL(base, id)
		want := "https://app.trazo.test/q/33333333-3333-4333-8333-333333333333"
		if got != want {
			t.Fatalf("ProductURL(%q) = %q, expected %q", base, got, want)
		}
	}
}

func TestLabelsCarryTheLink(t *testing.T) {
	id := uuid.New()
	loc := "C0706"
	svc := NewService(&fakeStore{items: []Item{{ID: id, SKU: "TOR-M6", Name: "Screw", Location: &loc}}}, "https://app.trazo.test/")
	got, err := svc.Labels(context.Background(), uuid.New(), Selection{ProductIDs: []uuid.UUID{id}})
	if err != nil {
		t.Fatal(err)
	}
	if got[0].URL != "https://app.trazo.test/q/"+id.String() || *got[0].Location != "C0706" {
		t.Fatalf("unexpected label %+v", got[0])
	}
}
