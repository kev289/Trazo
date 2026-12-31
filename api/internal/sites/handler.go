// HTTP layer of the sites module: reads the request, calls the service and responds with JSON.
package sites

import (
	"log"
	"net/http"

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
	mux.HandleFunc("GET /sites", h.list)
}

// GET /sites
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "no_organization", err.Error())
		return
	}
	sites, err := h.svc.List(r.Context(), orgID)
	if err != nil {
		log.Printf("sites: unexpected error: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "internal_error", "something went wrong, try again")
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"sites": sites})
}
