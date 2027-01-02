package purchases

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
)

// Unit tests of the rules, with a fake store instead of Postgres.

type fakeStore struct {
	store
	added    *ItemInput
	updated  *ItemUpdate
	receipts []receipt // what Receive's pick decided
	items    []receipt // the items the list has
}

func (f *fakeStore) Get(context.Context, uuid.UUID, uuid.UUID) (List, error) { return List{}, nil }

func (f *fakeStore) AddItem(_ context.Context, _, _ uuid.UUID, in ItemInput) error {
	f.added = &in
	return nil
}

func (f *fakeStore) UpdateItem(_ context.Context, _, _, _ uuid.UUID, in ItemUpdate) error {
	f.updated = &in
	return nil
}

func (f *fakeStore) Receive(_ context.Context, _, _, _ uuid.UUID, pick func([]receipt) ([]receipt, error)) (receiveResult, error) {
	out, err := pick(f.items)
	f.receipts = out
	return receiveResult{}, err
}

func ptr[T any](v T) *T { return &v }

func TestSuggestedQuantity(t *testing.T) {
	cases := []struct {
		stock, target, want float64
	}{
		{stock: 3, target: 10, want: 7},
		{stock: 0, target: 8, want: 8},
		{stock: 10, target: 10, want: 0},
		{stock: 12, target: 10, want: 0},
		{stock: 0.1, target: 0.4, want: 0.3},  // no 0.30000000000000004
		{stock: 1, target: 3.333, want: 2.34}, // rounded up, never short
	}
	for _, c := range cases {
		if got := SuggestedQuantity(c.stock, c.target); got != c.want {
			t.Errorf("SuggestedQuantity(%v, %v) = %v, want %v", c.stock, c.target, got, c.want)
		}
	}
}

func TestSuggestItemsSkipsProductsAtTheirTarget(t *testing.T) {
	low, full := uuid.New(), uuid.New()
	items := suggestItems([]suggestion{
		{ProductID: low, Supplier: ptr("Ferretería Norte"), Stock: 2, Target: 10},
		{ProductID: full, Stock: 10, Target: 10},
	})
	if len(items) != 1 || items[0].ProductID != low || items[0].Quantity != 8 || *items[0].Supplier != "Ferretería Norte" {
		t.Fatalf("unexpected items: %+v", items)
	}
}

func TestAddItemValidates(t *testing.T) {
	svc := &Service{store: &fakeStore{}}
	_, err := svc.AddItem(context.Background(), uuid.New(), uuid.New(), ItemInput{Quantity: 0})
	var valErr *ValidationError
	if !errors.As(err, &valErr) {
		t.Fatalf("expected a validation error, got %v", err)
	}
	if valErr.Fields["product_id"] != "required" || valErr.Fields["quantity"] != "must_be_positive" {
		t.Fatalf("unexpected fields: %v", valErr.Fields)
	}
}

func TestAddItemCleansTheSupplier(t *testing.T) {
	store := &fakeStore{}
	svc := &Service{store: store}
	_, err := svc.AddItem(context.Background(), uuid.New(), uuid.New(), ItemInput{ProductID: uuid.New(), Quantity: 2, Supplier: ptr("   ")})
	if err != nil {
		t.Fatal(err)
	}
	if store.added.Supplier != nil {
		t.Fatalf("a blank supplier should become nil (use the product's), got %q", *store.added.Supplier)
	}
}

func TestUpdateItemRejectsALongSupplier(t *testing.T) {
	svc := &Service{store: &fakeStore{}}
	long := make([]rune, maxSupplierLength+1)
	for i := range long {
		long[i] = 'a'
	}
	_, err := svc.UpdateItem(context.Background(), uuid.New(), uuid.New(), uuid.New(), ItemUpdate{Quantity: 1, Supplier: ptr(string(long))})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Fields["supplier"] != "too_long" {
		t.Fatalf("expected supplier too_long, got %v", err)
	}
}

func TestReceiveTakesListedQuantitiesForItemsLeftOut(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	store := &fakeStore{items: []receipt{{ItemID: a, Quantity: 5}, {ItemID: b, Quantity: 3}}}
	svc := &Service{store: store}
	_, err := svc.Receive(context.Background(), uuid.New(), uuid.New(), uuid.New(), ReceiveInput{
		Items: []ReceivedItem{{ItemID: b, Quantity: 0}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[uuid.UUID]float64{}
	for _, r := range store.receipts {
		got[r.ItemID] = r.Quantity
	}
	if got[a] != 5 || got[b] != 0 {
		t.Fatalf("expected a=5 (as listed) and b=0 (did not arrive), got %v", got)
	}
}

func TestReceiveRefusesItemsOfAnotherList(t *testing.T) {
	store := &fakeStore{items: []receipt{{ItemID: uuid.New(), Quantity: 5}}}
	svc := &Service{store: store}
	_, err := svc.Receive(context.Background(), uuid.New(), uuid.New(), uuid.New(), ReceiveInput{
		Items: []ReceivedItem{{ItemID: uuid.New(), Quantity: 1}},
	})
	if !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("expected ErrItemNotFound, got %v", err)
	}
}

func TestReceiveValidatesQuantities(t *testing.T) {
	svc := &Service{store: &fakeStore{}}
	id := uuid.New()
	_, err := svc.Receive(context.Background(), uuid.New(), uuid.New(), uuid.New(), ReceiveInput{
		Items: []ReceivedItem{{ItemID: id, Quantity: -1}, {ItemID: id, Quantity: 2}},
	})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Fields["items.0.quantity"] != "negative" || valErr.Fields["items.1.item_id"] != "duplicate" {
		t.Fatalf("unexpected result: %v", err)
	}
}

func TestListRejectsAnUnknownStatus(t *testing.T) {
	svc := &Service{store: &fakeStore{}}
	_, err := svc.List(context.Background(), uuid.New(), Filter{Status: "lost"})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Fields["status"] != "invalid_status" {
		t.Fatalf("unexpected result: %v", err)
	}
}
