// HTTP layer of the alerts module.
package alerts

import (
	"errors"
	"log"
	"net/http"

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

// Register adds the routes to the protected mux (they already require a session).
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /alerts", h.list)
	mux.HandleFunc("POST /alerts/{id}/acknowledge", h.acknowledge)
}

// GET /alerts?site_id=
//
// The active alerts, the unacknowledged first. site_id is optional and only
// matters for an admin (an operator always sees their own site).
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	session, _ := auth.SessionFrom(r.Context())
	if session.OrgID == uuid.Nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", auth.ErrNoOrganization.Error())
		return
	}

	var siteID *uuid.UUID
	if v := r.URL.Query().Get("site_id"); v != "" {
		id, err := uuid.Parse(v)
		if err != nil {
			httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
				Code:    "invalid_input",
				Message: "some fields have problems",
				Details: map[string]string{"site_id": "invalid_id"},
			})
			return
		}
		siteID = &id
	}

	list, err := h.svc.List(r.Context(), session.OrgID, viewerOf(session), siteID)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, list)
}

// POST /alerts/{id}/acknowledge
//
// Needs a real user, because the alert keeps who acknowledged it. Acknowledging
// it again answers 200 and keeps the first person and time.
func (h *Handler) acknowledge(w http.ResponseWriter, r *http.Request) {
	session, ok := auth.SessionFrom(r.Context())
	if !ok || session.UserID == uuid.Nil {
		httpjson.WriteError(w, http.StatusUnauthorized, "no_session", auth.ErrNoSession.Error())
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "alert_not_found", ErrNotFound.Error())
		return
	}

	a, err := h.svc.Acknowledge(r.Context(), session.OrgID, viewerOf(session), id)
	if err != nil {
		respondError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, a)
}

func viewerOf(s auth.Session) Viewer {
	return Viewer{UserID: s.UserID, Role: s.Role, SiteID: s.SiteID}
}

func respondError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpjson.WriteError(w, http.StatusNotFound, "alert_not_found", err.Error())
	case errors.Is(err, ErrResolved):
		httpjson.WriteError(w, http.StatusConflict, "alert_resolved", err.Error())
	default:
		log.Printf("alerts: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
	}
}
