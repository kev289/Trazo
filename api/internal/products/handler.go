// HTTP layer of the products module: reads the request, calls the service and
// responds with JSON.
//
// The handler has no business rules. Its job is to:
//  1. Take the data out of the request (path, query, body, headers).
//  2. Call the service.
//  3. Turn the result (or the error) into an HTTP response.
package products

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

const (
	defaultLimit = 50
	maxLimit     = 100
	maxPage      = 100_000 // cap so (page-1)*limit cannot overflow
)

// Handler exposes the HTTP routes of products.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register adds the products routes to the ServeMux.
//
// Since Go 1.22 a pattern can carry the method ("GET ") and wildcards
// ("{id}"). If a method arrives that the route does not have, the ServeMux
// answers 405 by itself; if the route does not exist, 404.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /products", h.list)
	mux.HandleFunc("POST /products", h.create)
	mux.HandleFunc("GET /products/{id}", h.detail)
	mux.HandleFunc("PUT /products/{id}", h.update)
	mux.HandleFunc("GET /products/code/{code}", h.byCode)
	mux.HandleFunc("PUT /products/{id}/sites/{site_id}/min-stock", auth.RequireRole(auth.RoleAdmin, h.setSiteMinStock))
}

// GET /products?q=screw&category_id=...&site_id=...&stock=low&page=1&limit=50
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}

	page, err := readPage(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_page", err.Error())
		return
	}

	filter, err := readFilter(r)
	if err != nil {
		respondError(w, err)
		return
	}

	products, err := h.svc.List(r.Context(), orgID, filter, page)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"products": products,
		"page":     page.Number,
		"limit":    page.Limit,
	})
}

// POST /products
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}

	var in ProductInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	p, err := h.svc.Create(r.Context(), orgID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	// 201 Created: something new was created. Location says where it is.
	w.Header().Set("Location", "/products/"+p.ID.String())
	httpjson.Write(w, http.StatusCreated, p)
}

// GET /products/{id}
func (h *Handler) detail(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}

	d, err := h.svc.Detail(r.Context(), orgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, d)
}

// PUT /products/{id}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}

	var in ProductInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	p, err := h.svc.Update(r.Context(), orgID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

// PUT /products/{id}/sites/{site_id}/min-stock  {"min_stock": 4} or {"min_stock": null}
//
// Admin only. Answers the product's detail, so the screen shows the new
// minimum without asking again.
func (h *Handler) setSiteMinStock(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	siteID, err := uuid.Parse(r.PathValue("site_id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "site_not_found", ErrSiteNotFound.Error())
		return
	}

	var in SiteMinStockInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}

	d, err := h.svc.SetSiteMinStock(r.Context(), orgID, id, siteID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, d)
}

// GET /products/code/{code}
func (h *Handler) byCode(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}

	p, err := h.svc.ByCode(r.Context(), orgID, r.PathValue("code"))
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

// respondError turns the service's errors into HTTP codes. It is the only
// place that decides which error is 400, 404, 409 or 500.
func respondError(w http.ResponseWriter, err error) {
	// errors.As pulls out the *ValidationError even if it is wrapped in another error.
	var valErr *ValidationError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code:    "invalid_input",
			Message: "some fields have problems",
			Details: valErr.Fields,
		})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrDuplicateSKU):
		httpjson.WriteError(w, http.StatusConflict, "duplicate_sku", err.Error())
	case errors.Is(err, ErrDuplicateBarcode):
		httpjson.WriteError(w, http.StatusConflict, "duplicate_barcode", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "site_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, ErrCategoryNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "category_not_found", err.Error())
	default:
		// Unexpected error (for example, the database went down). The detail
		// goes to the server log and not to the client, because it may hold
		// internal data.
		log.Printf("products: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}

// orgFrom reads the request's organization. If it cannot, it already responds
// 400 and returns ok=false so the handler stops there.
func orgFrom(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", err.Error())
		return uuid.Nil, false
	}
	return orgID, true
}

// idFrom reads the {id} from the path. An id that is not a UUID cannot exist: 404.
func idFrom(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}

// readFilter reads the list filters. An id that is not a UUID is an input
// error, not "no filter": a typo in a link should not show everything.
func readFilter(r *http.Request) (ListFilter, error) {
	query := r.URL.Query()
	f := ListFilter{Q: query.Get("q"), StockState: query.Get("stock")}
	fields := map[string]string{}
	for name, target := range map[string]**uuid.UUID{"category_id": &f.CategoryID, "site_id": &f.SiteID} {
		v := query.Get(name)
		if v == "" {
			continue
		}
		id, err := uuid.Parse(v)
		if err != nil {
			fields[name] = "unknown"
			continue
		}
		*target = &id
	}
	if len(fields) > 0 {
		return f, &ValidationError{Fields: fields}
	}
	return f, nil
}

// readPage reads ?page= and ?limit= with default values and a cap.
func readPage(r *http.Request) (Page, error) {
	p := Page{Number: 1, Limit: defaultLimit}
	query := r.URL.Query()

	if v := query.Get("page"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxPage {
			return p, errors.New("page must be a number between 1 and 100000")
		}
		p.Number = n
	}
	if v := query.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > maxLimit {
			return p, errors.New("limit must be a number between 1 and 100")
		}
		p.Limit = n
	}
	return p, nil
}
