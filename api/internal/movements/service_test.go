package movements

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

// Unit tests of the rules: they use a fake store instead of Postgres, so they
// run without a database. What they check is what the service decides before
// it writes anything (validation, sign, permissions).

// fakeStore remembers what the service asked it to write.
type fakeStore struct {
	recorded    *newMovement
	transferred *newTransfer
	listed      *Filter
	listRows    int // how many rows List returns
}

func (f *fakeStore) Record(_ context.Context, _ uuid.UUID, m newMovement) (Result, error) {
	f.recorded = &m
	return Result{Movement: Movement{Quantity: m.Quantity, Type: m.Type}}, nil
}

func (f *fakeStore) Transfer(_ context.Context, _ uuid.UUID, t newTransfer) (TransferResult, error) {
	f.transferred = &t
	return TransferResult{}, nil
}

func (f *fakeStore) List(_ context.Context, _ uuid.UUID, filter Filter, _, limit int) ([]HistoryItem, error) {
	f.listed = &filter
	n := min(f.listRows, limit)
	return make([]HistoryItem, n), nil
}

var (
	siteA    = uuid.New()
	siteB    = uuid.New()
	admin    = Actor{UserID: uuid.New(), Role: auth.RoleAdmin}
	operator = Actor{UserID: uuid.New(), Role: auth.RoleOperator, SiteID: &siteA}
)

const key = "6f1c2e0a-4b7d-4e55-9d0e-1a2b3c4d5e6f"

func ptr[T any](v T) *T { return &v }

func validOut() MovementInput {
	return MovementInput{ProductID: uuid.New(), SiteID: &siteA, Type: TypeOut, Quantity: 2, IdempotencyKey: key}
}

func TestRecordPutsTheSignForStockOuts(t *testing.T) {
	store := &fakeStore{}
	svc := &Service{store: store}

	if _, err := svc.Record(context.Background(), uuid.New(), operator, validOut()); err != nil {
		t.Fatal(err)
	}
	if store.recorded.Quantity != -2 {
		t.Fatalf("an out of 2 must be stored as -2, got %v", store.recorded.Quantity)
	}
	if store.recorded.UserID != operator.UserID {
		t.Fatal("the movement must carry the user who records it")
	}
}

func TestRecordUsesTheUsersSiteWhenNoneIsSent(t *testing.T) {
	store := &fakeStore{}
	svc := &Service{store: store}

	in := validOut()
	in.SiteID = nil
	if _, err := svc.Record(context.Background(), uuid.New(), operator, in); err != nil {
		t.Fatal(err)
	}
	if store.recorded.SiteID != siteA {
		t.Fatal("without site_id the movement goes to the operator's site")
	}
}

func TestRecordValidation(t *testing.T) {
	cases := []struct {
		name   string
		change func(*MovementInput)
		actor  Actor
		field  string
		code   string
	}{
		{"zero quantity", func(in *MovementInput) { in.Quantity = 0 }, admin, "quantity", "must_be_positive"},
		{"negative out", func(in *MovementInput) { in.Quantity = -2 }, admin, "quantity", "must_be_positive"},
		{"huge quantity", func(in *MovementInput) { in.Quantity = 7701234567890 }, admin, "quantity", "too_large"},
		{"no product", func(in *MovementInput) { in.ProductID = uuid.Nil }, admin, "product_id", "required"},
		{"no site, admin of every site", func(in *MovementInput) { in.SiteID = nil }, admin, "site_id", "required"},
		{"unknown type", func(in *MovementInput) { in.Type = "gift" }, admin, "type", "invalid_type"},
		{"transfer here", func(in *MovementInput) { in.Type = TypeTransfer }, admin, "type", "use_transfers"},
		{"no key", func(in *MovementInput) { in.IdempotencyKey = "" }, admin, "idempotency_key", "required"},
		{"key with a colon", func(in *MovementInput) { in.IdempotencyKey = "abcdefgh:out" }, admin, "idempotency_key", "invalid_key"},
		{"short key", func(in *MovementInput) { in.IdempotencyKey = "abc" }, admin, "idempotency_key", "invalid_key"},
		{"adjustment of zero", func(in *MovementInput) { in.Type = TypeAdjustment; in.Quantity = 0; in.Note = ptr("count") }, admin, "quantity", "must_not_be_zero"},
		{"adjustment without a note", func(in *MovementInput) { in.Type = TypeAdjustment; in.Quantity = -3; in.Note = ptr("  ") }, admin, "note", "required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			store := &fakeStore{}
			svc := &Service{store: store}
			in := validOut()
			c.change(&in)

			_, err := svc.Record(context.Background(), uuid.New(), c.actor, in)
			var valErr *ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("expected a ValidationError, got %v", err)
			}
			if got := valErr.Fields[c.field]; got != c.code {
				t.Fatalf("field %s: expected %q, got %q (all: %v)", c.field, c.code, got, valErr.Fields)
			}
			if store.recorded != nil {
				t.Fatal("nothing must be written when the input is invalid")
			}
		})
	}
}

func TestAdjustmentsAreAdminOnly(t *testing.T) {
	in := validOut()
	in.Type = TypeAdjustment
	in.Quantity = -3
	in.Note = ptr("count of Dec 31")

	svc := &Service{store: &fakeStore{}}
	if _, err := svc.Record(context.Background(), uuid.New(), operator, in); !errors.Is(err, ErrAdminOnly) {
		t.Fatalf("an operator must not adjust, got %v", err)
	}

	store := &fakeStore{}
	svc = &Service{store: store}
	if _, err := svc.Record(context.Background(), uuid.New(), admin, in); err != nil {
		t.Fatal(err)
	}
	if store.recorded.Quantity != -3 {
		t.Fatal("an adjustment keeps the sign it was sent with")
	}
}

func TestOperatorOnlyRecordsAtTheirSite(t *testing.T) {
	in := validOut()
	in.SiteID = &siteB
	svc := &Service{store: &fakeStore{}}
	if _, err := svc.Record(context.Background(), uuid.New(), operator, in); !errors.Is(err, ErrSiteNotAllowed) {
		t.Fatalf("expected ErrSiteNotAllowed, got %v", err)
	}
	// An admin can record at any site.
	if _, err := svc.Record(context.Background(), uuid.New(), admin, in); err != nil {
		t.Fatal(err)
	}
}

func TestTransferRules(t *testing.T) {
	base := TransferInput{ProductID: uuid.New(), ToSiteID: siteB, Quantity: 4, IdempotencyKey: key}

	t.Run("from defaults to the operator's site", func(t *testing.T) {
		store := &fakeStore{}
		if _, err := (&Service{store: store}).Transfer(context.Background(), uuid.New(), operator, base); err != nil {
			t.Fatal(err)
		}
		if store.transferred.FromSiteID != siteA || store.transferred.Quantity != 4 {
			t.Fatalf("unexpected transfer: %+v", store.transferred)
		}
	})

	t.Run("same site", func(t *testing.T) {
		in := base
		in.FromSiteID = &siteB
		_, err := (&Service{store: &fakeStore{}}).Transfer(context.Background(), uuid.New(), admin, in)
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Fields["to_site_id"] != "same_site" {
			t.Fatalf("expected same_site, got %v", err)
		}
	})

	t.Run("an operator cannot send from another site", func(t *testing.T) {
		in := base
		in.FromSiteID = &siteB
		in.ToSiteID = siteA
		_, err := (&Service{store: &fakeStore{}}).Transfer(context.Background(), uuid.New(), operator, in)
		if !errors.Is(err, ErrSiteNotAllowed) {
			t.Fatalf("expected ErrSiteNotAllowed, got %v", err)
		}
	})
}

func TestHistory(t *testing.T) {
	t.Run("an operator only sees their site", func(t *testing.T) {
		store := &fakeStore{}
		svc := &Service{store: store}
		if _, err := svc.List(context.Background(), uuid.New(), operator, Filter{Page: 1, Limit: 10}); err != nil {
			t.Fatal(err)
		}
		if store.listed.SiteID == nil || *store.listed.SiteID != siteA {
			t.Fatal("the operator's history must be filtered by their site")
		}
		_, err := svc.List(context.Background(), uuid.New(), operator, Filter{SiteID: &siteB, Page: 1, Limit: 10})
		if !errors.Is(err, ErrSiteNotAllowed) {
			t.Fatalf("expected ErrSiteNotAllowed, got %v", err)
		}
	})

	t.Run("has_more", func(t *testing.T) {
		for _, c := range []struct {
			rows    int
			want    int
			hasMore bool
		}{{3, 3, false}, {10, 10, false}, {25, 10, true}} {
			svc := &Service{store: &fakeStore{listRows: c.rows}}
			h, err := svc.List(context.Background(), uuid.New(), admin, Filter{Page: 1, Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(h.Movements) != c.want || h.HasMore != c.hasMore {
				t.Fatalf("%d rows: got %d and has_more=%v", c.rows, len(h.Movements), h.HasMore)
			}
		}
	})

	t.Run("to before from", func(t *testing.T) {
		now := time.Now()
		earlier := now.Add(-time.Hour)
		_, err := (&Service{store: &fakeStore{}}).List(context.Background(), uuid.New(), admin, Filter{From: &now, To: &earlier, Page: 1, Limit: 10})
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Fields["to"] != "before_from" {
			t.Fatalf("expected before_from, got %v", err)
		}
	})
}
