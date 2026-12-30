// Capa HTTP de la gestión de usuarios. Todas las rutas son solo para admin.
package usuarios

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

// Registrar agrega las rutas al mux protegido (ya pasan por el middleware de
// sesión). auth.SoloRol además exige rol admin.
func (h *Handler) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /usuarios", auth.SoloRol(auth.RolAdmin, h.listar))
	mux.HandleFunc("POST /usuarios", auth.SoloRol(auth.RolAdmin, h.crear))
	mux.HandleFunc("POST /usuarios/{id}/desactivar", auth.SoloRol(auth.RolAdmin, h.desactivar))
}

// GET /usuarios
func (h *Handler) listar(w http.ResponseWriter, r *http.Request) {
	sesion, _ := auth.SesionDe(r.Context()) // SoloRol ya revisó que exista
	usuarios, err := h.svc.Listar(r.Context(), sesion.OrgID)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{"usuarios": usuarios})
}

// POST /usuarios
func (h *Handler) crear(w http.ResponseWriter, r *http.Request) {
	sesion, _ := auth.SesionDe(r.Context())
	var datos DatosUsuario
	if err := httpjson.Decode(w, r, &datos); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "json_invalido", err.Error())
		return
	}
	u, err := h.svc.Crear(r.Context(), sesion.OrgID, datos)
	if err != nil {
		responderError(w, err)
		return
	}
	w.Header().Set("Location", "/usuarios/"+u.ID.String())
	httpjson.Write(w, http.StatusCreated, u)
}

// POST /usuarios/{id}/desactivar
func (h *Handler) desactivar(w http.ResponseWriter, r *http.Request) {
	sesion, _ := auth.SesionDe(r.Context())
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "no_encontrado", ErrNoEncontrado.Error())
		return
	}
	u, err := h.svc.Desactivar(r.Context(), sesion.OrgID, sesion.UsuarioID, id)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, u)
}

func responderError(w http.ResponseWriter, err error) {
	var errVal *ErrValidacion
	switch {
	case errors.As(err, &errVal):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Codigo:   "datos_invalidos",
			Mensaje:  "hay campos con problemas",
			Detalles: errVal.Campos,
		})
	case errors.Is(err, ErrNoEncontrado):
		httpjson.WriteError(w, http.StatusNotFound, "no_encontrado", err.Error())
	case errors.Is(err, ErrDesactivarseSolo):
		httpjson.WriteError(w, http.StatusBadRequest, "desactivarse_solo", err.Error())
	case errors.Is(err, auth.ErrCorreoEnUso):
		httpjson.WriteError(w, http.StatusConflict, "correo_en_uso", err.Error())
	case errors.Is(err, auth.ErrCarnetRepetido):
		httpjson.WriteError(w, http.StatusConflict, "carnet_repetido", err.Error())
	case errors.Is(err, auth.ErrSedeNoEncontrada):
		httpjson.WriteError(w, http.StatusBadRequest, "sede_no_encontrada", err.Error())
	default:
		log.Printf("usuarios: error inesperado: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "error_interno", "algo salió mal, intenta de nuevo")
	}
}
