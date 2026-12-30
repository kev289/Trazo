// Capa HTTP del módulo auth: registro, login, logout y GET /me.
package auth

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// Handler expone las rutas de auth.
type Handler struct {
	svc     *Service
	cookies cookies
}

// NewHandler arma el handler. cookieSegura debe ser true en producción.
func NewHandler(svc *Service, cookieSegura bool) *Handler {
	return &Handler{svc: svc, cookies: cookies{segura: cookieSegura}}
}

// Registrar agrega las rutas. Van en dos muxes:
//   - publico: se puede llamar sin sesión (registro, login, logout).
//   - protegido: pasa antes por Middleware.Requerir (GET /me).
func (h *Handler) Registrar(publico, protegido *http.ServeMux) {
	publico.HandleFunc("POST /auth/registro", h.registro)
	publico.HandleFunc("POST /auth/login", h.login)
	// Logout es público a propósito: tiene que funcionar aunque la sesión ya
	// esté vencida, para que el navegador igual bote la cookie.
	publico.HandleFunc("POST /auth/logout", h.logout)
	protegido.HandleFunc("GET /me", h.me)
}

// POST /auth/registro
func (h *Handler) registro(w http.ResponseWriter, r *http.Request) {
	var datos DatosRegistro
	if err := httpjson.Decode(w, r, &datos); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "json_invalido", err.Error())
		return
	}
	token, perfil, err := h.svc.Registrar(r.Context(), datos)
	if err != nil {
		responderError(w, err)
		return
	}
	h.cookies.poner(w, token, duracionSesion)
	httpjson.Write(w, http.StatusCreated, perfil)
}

// POST /auth/login
func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var datos DatosLogin
	if err := httpjson.Decode(w, r, &datos); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "json_invalido", err.Error())
		return
	}
	token, perfil, err := h.svc.Login(r.Context(), datos)
	if err != nil {
		responderError(w, err)
		return
	}
	h.cookies.poner(w, token, duracionSesion)
	httpjson.Write(w, http.StatusOK, perfil)
}

// POST /auth/logout
func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if token := tokenDe(r); token != "" {
		if err := h.svc.Logout(r.Context(), token); err != nil {
			responderError(w, err)
			return
		}
	}
	h.cookies.borrar(w)
	w.WriteHeader(http.StatusNoContent) // 204: salió bien y no hay nada que devolver
}

// GET /me
func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	sesion, ok := SesionDe(r.Context())
	if !ok || sesion.UsuarioID == uuid.Nil {
		// Llegó solo con X-Org-ID (modo dev): no hay usuario que mostrar.
		httpjson.WriteError(w, http.StatusUnauthorized, "sin_sesion", ErrSinSesion.Error())
		return
	}
	perfil, err := h.svc.Perfil(r.Context(), sesion)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, perfil)
}

// responderError traduce los errores del módulo a códigos HTTP.
func responderError(w http.ResponseWriter, err error) {
	var errVal *ErrValidacion
	var errIntentos *ErrDemasiadosIntentos
	switch {
	case errors.As(err, &errVal):
		httpjson.Write(w, http.StatusBadRequest, httpjson.Error{
			Codigo:   "datos_invalidos",
			Mensaje:  "hay campos con problemas",
			Detalles: errVal.Campos,
		})
	case errors.Is(err, ErrCredenciales):
		httpjson.WriteError(w, http.StatusUnauthorized, "credenciales_invalidas", err.Error())
	case errors.As(err, &errIntentos):
		// Retry-After le dice al cliente cuántos segundos esperar.
		w.Header().Set("Retry-After", strconv.Itoa(int(errIntentos.Espera.Seconds())+1))
		httpjson.WriteError(w, http.StatusTooManyRequests, "demasiados_intentos", err.Error())
	case errors.Is(err, ErrCorreoEnUso):
		httpjson.WriteError(w, http.StatusConflict, "correo_en_uso", err.Error())
	default:
		log.Printf("auth: error inesperado: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "error_interno", "algo salió mal, intenta de nuevo")
	}
}
