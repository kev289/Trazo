package labels

import (
	"bytes"
	"errors"
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
	// renderers by the name the API takes in ?format=. A new output format
	// (ZPL) is one more entry here.
	renderers map[string]Renderer
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc, renderers: map[string]Renderer{"pdf": PDF{}}}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /labels", h.labels)
}

// GET /labels?products=<id>,<id>   chosen products
// GET /labels?category_id=<id>     every product of a category
// GET /labels?site_id=<id>         every product with stock at a site (with its location)
//
// Optional: layout=letter-2x5|letter-3x10, start=<first free slot>, format=pdf.
//
// It is a GET so the browser can open the PDF in a new tab and the person
// prints it from there.
func (h *Handler) labels(w http.ResponseWriter, r *http.Request) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", err.Error())
		return
	}

	sel, opts, renderer, problems := h.parse(r)
	if len(problems) > 0 {
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code: "invalid_input", Message: "some parameters have problems", Details: problems,
		})
		return
	}

	labels, err := h.svc.Labels(r.Context(), orgID, sel)
	if err != nil {
		respondError(w, err)
		return
	}

	// The file is built in memory first: if something fails halfway, the
	// answer can still be a JSON error instead of half a PDF.
	var buf bytes.Buffer
	if err := renderer.Render(&buf, labels, opts); err != nil {
		log.Printf("labels: rendering: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
		return
	}

	w.Header().Set("Content-Type", renderer.ContentType())
	// inline: the browser shows it instead of downloading it at once.
	w.Header().Set("Content-Disposition", `inline; filename="trazo-labels.`+renderer.FileExtension()+`"`)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Label-Count", strconv.Itoa(len(labels)))
	w.WriteHeader(http.StatusOK)
	w.Write(buf.Bytes())
}

// parse reads the query string. Every problem is gathered with a code, as in
// the other modules, so the frontend can translate them.
func (h *Handler) parse(r *http.Request) (Selection, Options, Renderer, map[string]string) {
	q := r.URL.Query()
	problems := map[string]string{}
	var sel Selection

	if v := strings.TrimSpace(q.Get("products")); v != "" {
		for _, part := range strings.Split(v, ",") {
			id, err := uuid.Parse(strings.TrimSpace(part))
			if err != nil {
				problems["products"] = "invalid_id"
				break
			}
			sel.ProductIDs = append(sel.ProductIDs, id)
		}
	}
	sel.CategoryID = optionalID(q.Get("category_id"), "category_id", problems)
	sel.SiteID = optionalID(q.Get("site_id"), "site_id", problems)

	layoutName := q.Get("layout")
	if layoutName == "" {
		layoutName = DefaultLayout
	}
	layout, ok := Layouts[layoutName]
	if !ok {
		problems["layout"] = "unknown_layout"
	}

	opts := Options{Layout: layout, Start: 1}
	if v := q.Get("start"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || (ok && n > layout.PerPage()) {
			problems["start"] = "out_of_range"
		} else {
			opts.Start = n
		}
	}

	format := q.Get("format")
	if format == "" {
		format = "pdf"
	}
	renderer, found := h.renderers[format]
	if !found {
		problems["format"] = "unsupported_format"
	}
	return sel, opts, renderer, problems
}

func optionalID(v, field string, problems map[string]string) *uuid.UUID {
	if v = strings.TrimSpace(v); v == "" {
		return nil
	}
	id, err := uuid.Parse(v)
	if err != nil {
		problems[field] = "invalid_id"
		return nil
	}
	return &id
}

func respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNoSelection):
		httpjson.WriteError(w, http.StatusBadRequest, "no_selection", err.Error())
	case errors.Is(err, ErrMixedSelection):
		httpjson.WriteError(w, http.StatusBadRequest, "mixed_selection", err.Error())
	case errors.Is(err, ErrTooMany):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code: "too_many_labels", Message: err.Error(),
			Details: map[string]string{"max": strconv.Itoa(MaxLabels)},
		})
	case errors.Is(err, ErrMissing):
		httpjson.WriteError(w, http.StatusNotFound, "products_not_found", err.Error())
	case errors.Is(err, ErrNothingToPrint):
		httpjson.WriteError(w, http.StatusNotFound, "no_products", err.Error())
	default:
		log.Printf("labels: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
