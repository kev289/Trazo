// HTTP layer of the movements module: reads the request, calls the service and
// responds with JSON. No business rules live here.
package movements

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

const (
	defaultLimit = 50
	maxLimit     = 100
	maxPage      = 100_000
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Register adds the routes to the protected mux (they already require a session).
//
// The three ways of recording (QR, kiosk with a scanner, badge) all end in
// POST /movements: the body is the same whatever screen sends it.
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /movements", h.record)
	mux.HandleFunc("POST /transfers", h.transfer)
	mux.HandleFunc("GET /movements", h.list)
}

// POST /movements
//
// 201 when the movement is new. 200 with "replayed": true when the same
// idempotency key had already been recorded: the client can treat both as
// success, which is exactly what a retry needs.
func (h *Handler) record(w http.ResponseWriter, r *http.Request) {
	orgID, actor, ok := writer(w, r)
	if !ok {
		return
	}
	var in MovementInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := h.svc.Record(r.Context(), orgID, actor, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, statusFor(w, res.Replayed), res)
}

// POST /transfers
func (h *Handler) transfer(w http.ResponseWriter, r *http.Request) {
	orgID, actor, ok := writer(w, r)
	if !ok {
		return
	}
	var in TransferInput
	if err := httpjson.Decode(w, r, &in); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "invalid_json", err.Error())
		return
	}
	res, err := h.svc.Transfer(r.Context(), orgID, actor, in)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, statusFor(w, res.Replayed), res)
}

// GET /movements?product_id=&site_id=&from=&to=&page=&limit=
//
// from and to are RFC 3339 times (2026-12-31T00:00:00-05:00). The browser
// turns "the day the person picked" into times in their own time zone, so the
// server never has to guess one.
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	if session.OrgID == uuid.Nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", auth.ErrNoOrganization.Error())
		return
	}

	f, fields := readFilter(r)
	if len(fields) > 0 {
		respondError(w, &ValidationError{Fields: fields})
		return
	}

	actor := Actor{UserID: session.UserID, Role: session.Role, SiteID: session.SiteID}
	history, err := h.svc.List(r.Context(), session.OrgID, actor, f)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, history)
}

// writer reads who is recording. Recording needs a real user (user_id goes in
// the movement), so the X-Org-ID shortcut of dev mode is not enough here.
func writer(w http.ResponseWriter, r *http.Request) (uuid.UUID, Actor, bool) {
	session, ok := auth.SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return uuid.Nil, Actor{}, false
	}
	return session.OrgID, Actor{UserID: session.UserID, Role: session.Role, SiteID: session.SiteID}, true
}

func statusFor(w http.ResponseWriter, replayed bool) int {
	if replayed {
		w.Header().Set("Idempotent-Replayed", "true")
		return http.StatusOK
	}
	return http.StatusCreated
}

func readFilter(r *http.Request) (Filter, map[string]string) {
	query := r.URL.Query()
	f := Filter{Page: 1, Limit: defaultLimit}
	fields := map[string]string{}

	readUUID := func(name string) *uuid.UUID {
		v := query.Get(name)
		if v == "" {
			return nil
		}
		id, err := uuid.Parse(v)
		if err != nil {
			fields[name] = "invalid_id"
			return nil
		}
		return &id
	}
	readTime := func(name string) *time.Time {
		v := query.Get(name)
		if v == "" {
			return nil
		}
		t, err := time.Parse(time.RFC3339, v)
		if err != nil {
			fields[name] = "invalid_date"
			return nil
		}
		return &t
	}
	readInt := func(name string, min, max int, dst *int) {
		v := query.Get(name)
		if v == "" {
			return
		}
		n, err := strconv.Atoi(v)
		if err != nil || n < min || n > max {
			fields[name] = "out_of_range"
			return
		}
		*dst = n
	}

	f.ProductID = readUUID("product_id")
	f.SiteID = readUUID("site_id")
	f.From = readTime("from")
	f.To = readTime("to")
	readInt("page", 1, maxPage, &f.Page)
	readInt("limit", 1, maxLimit, &f.Limit)
	return f, fields
}

// respondError is the only place that decides the HTTP code of each error.
func respondError(w http.ResponseWriter, err error) {
	var valErr *ValidationError
	var insufficient *InsufficientStockError
	switch {
	case errors.As(err, &valErr):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Code:    "invalid_input",
			Message: "some fields have problems",
			Details: valErr.Fields,
		})
	case errors.As(err, &insufficient):
		// 409 Conflict: the request is fine, but the current state (the
		// stock) does not allow it. "available" travels as text because
		// details is a map of strings; the frontend turns it into a number.
		httpjson.Write(w, http.StatusConflict, httpjson.Error{
			Code:    "insufficient_stock",
			Message: err.Error(),
			Details: map[string]string{"available": strconv.FormatFloat(insufficient.Available, 'f', -1, 64)},
		})
	case errors.Is(err, ErrIdempotencyConflict):
		httpjson.WriteError(w, http.StatusConflict, "idempotency_key_reused", err.Error())
	case errors.Is(err, ErrProductNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "product_not_found", err.Error())
	case errors.Is(err, ErrSiteNotFound):
		httpjson.WriteError(w, http.StatusBadRequest, "site_not_found", err.Error())
	case errors.Is(err, ErrSiteInactive):
		httpjson.WriteError(w, http.StatusConflict, "site_inactive", err.Error())
	case errors.Is(err, ErrSiteNotAllowed):
		httpjson.WriteError(w, http.StatusForbidden, "site_not_allowed", err.Error())
	case errors.Is(err, ErrAdminOnly):
		httpjson.WriteError(w, http.StatusForbidden, "forbidden", err.Error())
	default:
		log.Printf("movements: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
