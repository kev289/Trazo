// HTTP layer of the supplier invoices. Every route is for admins.
package invoices

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"path"
	"strings"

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
	admin := func(fn http.HandlerFunc) http.HandlerFunc { return auth.RequireRole(auth.RoleAdmin, fn) }
	mux.HandleFunc("GET /invoices", admin(h.list))
	mux.HandleFunc("POST /invoices", admin(h.upload))
	mux.HandleFunc("GET /invoices/{id}", admin(h.get))
	mux.HandleFunc("GET /invoices/{id}/file", admin(h.file))
	mux.HandleFunc("PUT /invoices/{id}/lines/{line_id}", admin(h.setLine))
	mux.HandleFunc("POST /invoices/{id}/receive", admin(h.receive))
	mux.HandleFunc("DELETE /invoices/{id}", admin(h.delete))
}

func session(w http.ResponseWriter, r *http.Request) (auth.Session, bool) {
	s, ok := auth.SessionFrom(r.Context())
	if !ok || s.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return s, false
	}
	return s, true
}

func pathID(w http.ResponseWriter, r *http.Request, name string, notFound error) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		respondError(w, notFound)
		return uuid.Nil, false
	}
	return id, true
}

// POST /invoices (multipart: file = the .zip or .xml, site_id = where the goods entered)
//
// 201 with the draft. 409 "invoice_exists" (details.invoice_id) when the same
// CUFE was already uploaded.
func (h *Handler) upload(w http.ResponseWriter, r *http.Request) {
	s, ok := session(w, r)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, MaxFileSize+64<<10)
	file, header, err := r.FormFile("file")
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			httpjson.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is larger than 5 MB")
			return
		}
		respondError(w, &ValidationError{Fields: map[string]string{"file": "required"}})
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, MaxFileSize+1))
	if err != nil || len(data) > MaxFileSize {
		httpjson.WriteError(w, http.StatusRequestEntityTooLarge, "file_too_large", "the file is larger than 5 MB")
		return
	}
	siteID, err := uuid.Parse(r.FormValue("site_id"))
	if err != nil {
		respondError(w, &ValidationError{Fields: map[string]string{"site_id": "required"}})
		return
	}
	inv, err := h.svc.Upload(r.Context(), s.OrgID, s.UserID, siteID, header.Filename, data)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusCreated, inv)
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	list, err := h.svc.List(r.Context(), s.OrgID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"invoices": list})
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	inv, err := h.svc.Get(r.Context(), s.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, inv)
}

// GET /invoices/{id}/file: the original file, as it was uploaded.
func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	name, data, err := h.svc.File(r.Context(), s.OrgID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	ctype := "application/zip"
	if strings.EqualFold(path.Ext(name), ".xml") {
		ctype = "application/xml"
	}
	// Only the base name, and no quotes, goes into the header.
	safe := strings.NewReplacer(`"`, "", "\\", "", "\r", "", "\n", "").Replace(path.Base(name))
	w.Header().Set("Content-Type", ctype)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"; filename*=UTF-8''%s`, safe, url.PathEscape(safe)))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	if _, err := w.Write(data); err != nil {
		log.Printf("invoices: writing file: %v", err)
	}
}

func (h *Handler) setLine(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	lineID, ok := pathID(w, r, "line_id", ErrLineNotFound)
	if !ok {
		return
	}
	var in LineInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	inv, err := h.svc.SetLine(r.Context(), s.OrgID, id, lineID, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, inv)
}

func (h *Handler) receive(w http.ResponseWriter, r *http.Request) {
	s, ok := session(w, r)
	if !ok {
		return
	}
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	inv, err := h.svc.Receive(r.Context(), s.OrgID, s.UserID, id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, inv)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	s, _ := auth.SessionFrom(r.Context())
	id, ok := pathID(w, r, "id", ErrNotFound)
	if !ok {
		return
	}
	if err := h.svc.Delete(r.Context(), s.OrgID, id); err != nil {
		respondError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var dup *DuplicateError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{Code: "invalid_input", Message: "some fields have problems", Details: valErr.Fields})
	case errors.As(err, &dup):
		httpjson.Write(w, http.StatusConflict, httpjson.Error{Code: "invoice_exists", Message: err.Error(), Details: map[string]string{"invoice_id": dup.InvoiceID.String()}})
	case errors.Is(err, ErrUnsupportedFile):
		httpjson.WriteError(w, http.StatusBadRequest, "unsupported_invoice_file", err.Error())
	case errors.Is(err, ErrNotAnInvoice):
		httpjson.WriteError(w, http.StatusBadRequest, "not_an_invoice", err.Error())
	case errors.Is(err, ErrUnreadable):
		httpjson.WriteError(w, http.StatusBadRequest, "unreadable_invoice", err.Error())
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "invoice_not_found", err.Error())
	case errors.Is(err, ErrLineNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "invoice_line_not_found", err.Error())
	case errors.Is(err, ErrProductNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "product_not_found", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, ErrReceived):
		httpjson.WriteError(w, http.StatusConflict, "invoice_received", err.Error())
	case errors.Is(err, ErrNothingToEnter):
		httpjson.WriteError(w, http.StatusConflict, "invoice_nothing_to_enter", err.Error())
	default:
		log.Printf("invoices: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
