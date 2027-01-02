package counts

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

func ptr[T any](v T) *T { return &v }

func TestCreateValidatesTheScope(t *testing.T) {
	svc := &Service{}
	cases := []struct {
		in   CreateInput
		want string
	}{
		{CreateInput{SiteID: uuid.New(), Kind: KindCycle}, "cycle_needs_scope"},
		{CreateInput{SiteID: uuid.New(), Kind: KindCycle, LocationPrefix: ptr("   ")}, "cycle_needs_scope"},
		{CreateInput{SiteID: uuid.New(), Kind: KindFull, CategoryID: ptr(uuid.New())}, "full_has_no_scope"},
		{CreateInput{SiteID: uuid.New(), Kind: "weekly"}, "invalid_kind"},
		{CreateInput{SiteID: uuid.New()}, "required"},
	}
	for _, c := range cases {
		_, err := svc.Create(context.Background(), uuid.New(), Actor{}, c.in)
		var valErr *ValidationError
		if !errors.As(err, &valErr) || valErr.Fields["kind"] != c.want {
			t.Errorf("%+v: expected kind %q, got %v", c.in, c.want, err)
		}
	}
}

func TestDifferenceRemovesFloatNoise(t *testing.T) {
	if d := difference(0.3, 0.1+0.2); d != 0 {
		t.Fatalf("0.3 counted against 0.1 + 0.2 is no difference, got %v", d)
	}
	if d := difference(8, 10); d != -2 {
		t.Fatalf("got %v", d)
	}
}

func TestOperatorsUseTheirOwnSiteOnly(t *testing.T) {
	site := uuid.New()
	op := Actor{Role: auth.RoleOperator, SiteID: &site}
	if !op.canUseSite(site) || op.canUseSite(uuid.New()) {
		t.Fatal("an operator uses their own site and no other")
	}
	if !(Actor{Role: auth.RoleAdmin}).canUseSite(uuid.New()) {
		t.Fatal("an admin uses every site")
	}
	svc := &Service{}
	if _, err := svc.List(context.Background(), uuid.New(), op, Filter{SiteID: ptr(uuid.New())}); !errors.Is(err, ErrSiteNotAllowed) {
		t.Fatalf("expected ErrSiteNotAllowed, got %v", err)
	}
}

func TestCountedMustBeANumberOfThings(t *testing.T) {
	svc := &Service{}
	_, err := svc.Scan(context.Background(), uuid.New(), Actor{}, uuid.New(), ScanInput{Counted: -1})
	var valErr *ValidationError
	if !errors.As(err, &valErr) || valErr.Fields["counted"] != "negative" || valErr.Fields["code"] != "required" {
		t.Fatalf("unexpected result: %v", err)
	}
}
