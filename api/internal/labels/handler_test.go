package labels

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

// serve calls GET path on the handler with a session of orgID and a fake store.
func serve(t *testing.T, store Store, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	NewHandler(NewService(store, "https://app.trazo.test")).Register(mux)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req = req.WithContext(auth.WithSession(req.Context(), auth.Session{OrgID: uuid.New()}))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	return rec
}

func errorBody(t *testing.T, rec *httptest.ResponseRecorder) (string, map[string]string) {
	t.Helper()
	var body struct {
		Code    string            `json:"code"`
		Details map[string]string `json:"details"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("the error is not JSON: %s", rec.Body.String())
	}
	return body.Code, body.Details
}

func TestHandlerReturnsAPDF(t *testing.T) {
	id := uuid.New()
	rec := serve(t, &fakeStore{items: []Item{{ID: id, SKU: "TOR-M6", Name: "Screw"}}}, "/labels?products="+id.String())

	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/pdf" {
		t.Fatalf("Content-Type %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); cd != `inline; filename="trazo-labels.pdf"` {
		t.Fatalf("Content-Disposition %q", cd)
	}
	if rec.Header().Get("X-Label-Count") != "1" || !bytes.HasPrefix(rec.Body.Bytes(), []byte("%PDF-")) {
		t.Fatal("expected one label in a PDF")
	}
}

func TestHandlerInvalidParameters(t *testing.T) {
	store := &fakeStore{items: items(1)}
	cases := []struct {
		query string
		field string
		code  string
	}{
		{"products=not-an-id", "products", "invalid_id"},
		{"category_id=x", "category_id", "invalid_id"},
		{"site_id=x", "site_id", "invalid_id"},
		{"site_id=" + uuid.NewString() + "&layout=a4-99", "layout", "unknown_layout"},
		{"site_id=" + uuid.NewString() + "&start=0", "start", "out_of_range"},
		{"site_id=" + uuid.NewString() + "&start=11", "start", "out_of_range"}, // the default sheet has 10
		{"site_id=" + uuid.NewString() + "&format=zpl", "format", "unsupported_format"},
	}
	for _, tc := range cases {
		rec := serve(t, store, "/labels?"+tc.query)
		code, details := errorBody(t, rec)
		if rec.Code != http.StatusBadRequest || code != "invalid_input" || details[tc.field] != tc.code {
			t.Errorf("%s: status %d, %s %v", tc.query, rec.Code, code, details)
		}
	}
}

func TestHandlerStartFollowsTheLayout(t *testing.T) {
	// The small sheet has 30 slots, so start=25 is valid there.
	rec := serve(t, &fakeStore{items: items(1)}, "/labels?site_id="+uuid.NewString()+"&layout=letter-3x10&start=25")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body.String())
	}
}

func TestHandlerServiceErrors(t *testing.T) {
	id := uuid.NewString()
	cases := []struct {
		name   string
		store  *fakeStore
		query  string
		status int
		code   string
	}{
		{"no selection", &fakeStore{}, "", http.StatusBadRequest, "no_selection"},
		{"mixed", &fakeStore{}, "products=" + id + "&site_id=" + id, http.StatusBadRequest, "mixed_selection"},
		{"empty site", &fakeStore{}, "site_id=" + id, http.StatusNotFound, "no_products"},
		{"missing product", &fakeStore{}, "products=" + id, http.StatusNotFound, "products_not_found"},
		{"too many", &fakeStore{items: items(MaxLabels + 1)}, "site_id=" + id, http.StatusBadRequest, "too_many_labels"},
	}
	for _, tc := range cases {
		rec := serve(t, tc.store, "/labels?"+tc.query)
		code, _ := errorBody(t, rec)
		if rec.Code != tc.status || code != tc.code {
			t.Errorf("%s: status %d code %q, expected %d %q", tc.name, rec.Code, code, tc.status, tc.code)
		}
	}
}
