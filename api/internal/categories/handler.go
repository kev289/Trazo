// HTTP layer of the categories module. Everyone in the organization can read
// categories (the product form needs them); only an admin creates, edits or
// deletes them.
package categories

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /categories", h.list)
	mux.HandleFunc("GET /categories/{id}", h.get)
	mux.HandleFunc("POST /categories", auth.RequireRole(auth.RoleAdmin, h.create))
	mux.HandleFunc("PUT /categories/{id}", auth.RequireRole(auth.RoleAdmin, h.update))
	mux.HandleFunc("DELETE /categories/{id}", auth.RequireRole(auth.RoleAdmin, h.delete))
}

// GET /categories
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	categories, err := h.svc.List(r.Context(), orgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"categories": categories})
}

// GET /categories/{id}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	c, err := h.svc.Get(r.Context(), orgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

// POST /categories
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	var in CategoryInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.Create(r.Context(), orgID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	w.Header().Set("Location", "/categories/"+c.ID.String())
	httpjson.Write(w, http.StatusCreated, c)
}

// PUT /categories/{id}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	var in CategoryInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	c, err := h.svc.Update(r.Context(), orgID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, c)
}

// DELETE /categories/{id}
func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgFrom(w, r)
	if !ok {
		return
	}
	id, ok := idFrom(w, r)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), orgID, id); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var conflict *SchemaConflictError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code:    "invalid_input",
			Message: "some fields have problems",
			Details: valErr.Fields,
		})
	case errors.As(err, &conflict):
		// details: one entry per attribute key with its problem code, plus
		// "products" with how many products would break.
		details := map[string]string{"products": strconv.Itoa(conflict.Products)}
		for key, problem := range conflict.Fields {
			details["attributes."+key] = problem
		}
		httpjson.Write(w, http.StatusConflict, httpjson.Error{
			Code:    "schema_breaks_products",
			Message: conflict.Error(),
			Details: details,
		})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.Is(err, ErrDuplicateName):
		httpjson.WriteError(w, http.StatusConflict, "duplicate_category", err.Error())
	case errors.Is(err, ErrInUse):
		httpjson.WriteError(w, http.StatusConflict, "category_in_use", err.Error())
	default:
		log.Printf("categories: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}

func orgFrom(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", err.Error())
		return uuid.Nil, false
	}
	return orgID, true
}

func idFrom(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return uuid.Nil, false
	}
	return id, true
}
