// HTTP layer of user management. Every route is admin only.
package users

import (
	"errors"
	"log"
	"net/http"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
	"github.com/kev289/trazo/api/internal/sites"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register adds the routes to the protected mux (they already go through the
// session middleware). auth.RequireRole also demands the admin role.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /users", auth.RequireRole(auth.RoleAdmin, h.list))
	mux.HandleFunc("POST /users", auth.RequireRole(auth.RoleAdmin, h.create))
	mux.HandleFunc("POST /users/{id}/deactivate", auth.RequireRole(auth.RoleAdmin, h.deactivate))
}

// GET /users
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context()) // RequireRole already checked it exists
	users, err := h.svc.List(r.Context(), session.OrgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"users": users})
}

// POST /users
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	var in UserInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	u, err := h.svc.Create(r.Context(), session.OrgID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	w.Header().Set("Location", "/users/"+u.ID.String())
	httpjson.Write(w, http.StatusCreated, u)
}

// POST /users/{id}/deactivate
func (h *Handler) deactivate(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "not_found", ErrNotFound.Error())
		return
	}
	u, err := h.svc.Deactivate(r.Context(), session.OrgID, session.UserID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, u)
}

func respondError(w http.ResponseWriter, err error) {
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
	case errors.Is(err, ErrDeactivateSelf):
		httpjson.WriteError(w, http.StatusBadRequest, "cannot_deactivate_self", err.Error())
	case errors.Is(err, auth.ErrEmailInUse):
		httpjson.WriteError(w, http.StatusConflict, "email_in_use", err.Error())
	case errors.Is(err, auth.ErrDuplicateBadge):
		httpjson.WriteError(w, http.StatusConflict, "duplicate_badge", err.Error())
	case errors.Is(err, sites.ErrInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, auth.ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	default:
		log.Printf("users: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
