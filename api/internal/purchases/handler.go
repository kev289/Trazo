// HTTP layer of the purchase lists module. Every route is for admins.
package purchases

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"time"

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

// Register adds the routes to the protected mux.
func (h *Handler) Register(mux *http.ServeMux) {
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(auth.RoleAdmin, fn) }
	mux.HandleFunc("GET /purchase-lists", admin(h.list))
	mux.HandleFunc("POST /purchase-lists", admin(h.create))
	mux.HandleFunc("GET /purchase-lists/{id}", admin(h.get))
	mux.HandleFunc("GET /purchase-lists/{id}/export", admin(h.export))
	mux.HandleFunc("POST /purchase-lists/{id}/items", admin(h.addItem))
	mux.HandleFunc("PUT /purchase-lists/{id}/items/{item_id}", admin(h.updateItem))
	mux.HandleFunc("DELETE /purchase-lists/{id}/items/{item_id}", admin(h.deleteItem))
	mux.HandleFunc("POST /purchase-lists/{id}/receive", admin(h.receive))
	mux.HandleFunc("POST /purchase-lists/{id}/cancel", admin(h.cancel))
}

// GET /purchase-lists?site_id=&status=
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	f := Filter{Status: r.URL.Query().Get("status")}
	if v := r.URL.Query().Get("site_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			respondError(w, &ValidationError{Fields: map[string]string{"site_id": "invalid_id"}})
			return
		}
		f.SiteID = &id
	}
	lists, err := h.svc.List(r.Context(), session.OrgID, f)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"lists": lists})
}

// POST /purchase-lists {"site_id": "..."}
//
// 201 with the new list. 409 "purchase_list_open" when the site already has
// an open list; details.list_id says which, so the screen can open it.
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	session, ok := user(w, r)
	if !ok {
		return
	}
	var in CreateInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	l, err := h.svc.Create(r.Context(), session.OrgID, session.UserID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, l)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	l, err := h.svc.Get(r.Context(), session.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, l)
}

// GET /purchase-lists/{id}/export?format=xlsx|csv|pdf&lang=es|en&tz=America/Bogota&supplier=
//
// supplier left out = every item; supplier= (empty) = the items without one.
// tz is the IANA time zone of the browser, for the date printed on the file.
func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	query := r.URL.Query()
	opts := ExportOptions{Format: query.Get("format"), Lang: query.Get("lang"), Location: time.UTC}
	if query.Has("supplier") {
		s := query.Get("supplier")
		opts.Supplier = &s
	}
	if tz := query.Get("tz"); tz != "" {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			respondError(w, &ValidationError{Fields: map[string]string{"tz": "invalid_time_zone"}})
			return
		}
		opts.Location = loc
	}

	l, err := h.svc.Get(r.Context(), session.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	f, err := Export(l, opts)
	if err != nil {
		respondError(w, err)
		return
	}
	w.Header().Set("Content-Type", f.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, f.Name, url.PathEscape(f.Name)))
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(f.Body); err != nil {
		log.Printf("purchases: writing export: %v", err)
	}
}

func (h *Handler) addItem(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	var in ItemInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	l, err := h.svc.AddItem(r.Context(), session.OrgID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, l)
}

func (h *Handler) updateItem(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "item_id", ErrItemNotFound)
	if !ok {
		return
	}
	var in ItemUpdate
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	l, err := h.svc.UpdateItem(r.Context(), session.OrgID, id, itemID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, l)
}

func (h *Handler) deleteItem(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	itemID, ok := pathID(w, r, "item_id", ErrItemNotFound)
	if !ok {
		return
	}
	l, err := h.svc.DeleteItem(r.Context(), session.OrgID, id, itemID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, l)
}

// POST /purchase-lists/{id}/receive {"items": [{"item_id": "...", "quantity": 4}]}
//
// An empty body ({}) means everything arrived as listed.
func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	session, ok := user(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	var in ReceiveInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	l, err := h.svc.Receive(r.Context(), session.OrgID, session.UserID, id, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, l)
}

func (h *Handler) cancel(w http.ResponseWriter, r *http.Request) {
	session, ok := user(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	l, err := h.svc.Cancel(r.Context(), session.OrgID, session.UserID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, l)
}

// user reads the session and requires a real user: a list keeps who made,
// received or cancelled it.
func user(w http.ResponseWriter, r *http.Request) (auth.Session, bool) {
	session, ok := auth.SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return auth.Session{}, false
	}
	return session, true
}

// pathID reads an id from the path. One that is not a UUID cannot exist, so
// it answers the not-found error of that id.
func pathID(w http.ResponseWriter, r *http.Request, name string, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		respondError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var open *OpenListError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields,
		})
	case errors.As(err, &open):
		httpjson.Write(w, http.StatusConflict, httpjson.Error{
			Code: "purchase_list_open", Message: err.Error(), Details: map[string]string{"list_id": open.ListID.String()},
		})
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "purchase_list_not_found", err.Error())
	case errors.Is(err, ErrItemNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "purchase_item_not_found", err.Error())
	case errors.Is(err, ErrProductNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "product_not_found", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, ErrClosed):
		httpjson.WriteError(w, http.StatusConflict, "purchase_list_closed", err.Error())
	case errors.Is(err, ErrDuplicateItem):
		httpjson.WriteError(w, http.StatusConflict, "purchase_item_duplicate", err.Error())
	default:
		log.Printf("purchases: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
