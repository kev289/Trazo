package alerts

import (
	"testing"

	"github.com/google/uuid"
)

func TestDecide(t *testing.T) {
	none := current{}
	active := func(q, min float64) current { return current{exists: true, quantity: q, minStock: min} }

	cases := []struct {
		name     string
		below    bool
		quantity float64
		min      float64
		alert    current
		want     action
	}{
		{"low without an alert opens one", true, 3, 5, none, actionOpen},
		{"low with the same alert does nothing", true, 3, 5, active(3, 5), actionNone},
		{"low with another quantity refreshes", true, 2, 5, active(3, 5), actionRefresh},
		{"low with another minimum refreshes", true, 3, 4, active(3, 5), actionRefresh},
		{"back above the minimum resolves", false, 6, 5, active(3, 5), actionResolve},
		{"fine without an alert does nothing", false, 6, 5, none, actionNone},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := decide(c.below, c.quantity, c.min, c.alert); got != c.want {
				t.Fatalf("decide = %v, expected %v", got, c.want)
			}
		})
	}
}

func TestParseScope(t *testing.T) {
	org, product := uuid.New(), uuid.New()

	s, err := ParseScope(`{"org_id":"` + org.String() + `","product_id":"` + product.String() + `","site_id":null}`)
	if err != nil {
		t.Fatal(err)
	}
	if s.OrgID != org || s.ProductID == nil || *s.ProductID != product || s.SiteID != nil {
		t.Fatalf("unexpected scope %+v", s)
	}

	for _, bad := range []string{`not json`, `{}`, `{"org_id":"nope"}`} {
		if _, err := ParseScope(bad); err == nil {
			t.Errorf("ParseScope(%q) should fail", bad)
		}
	}
}
