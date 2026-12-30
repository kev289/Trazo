package auth

import (
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

// nombreCookie es el nombre de la cookie de sesión.
const nombreCookie = "trazo_sesion"

// cookies arma la cookie de sesión siempre igual en el login, el registro y el
// logout.
type cookies struct {
	segura bool // Secure: solo viaja por HTTPS. Apagada solo en modo dev.
}

// poner guarda el token en el navegador.
//   - HttpOnly: el JavaScript de la página no la puede leer. Si alguien logra
//     meter un script en la página (XSS), igual no se puede robar el token.
//   - Secure: el navegador solo la manda por HTTPS.
//   - SameSite=Lax: el navegador no la manda en peticiones POST que vienen de
//     otros sitios. Eso frena el CSRF (una página ajena que hace que tu
//     navegador mande un POST a Trazo con tu sesión).
func (c cookies) poner(w http.ResponseWriter, token string, duracion time.Duration) {
	http.SetCookie(w, &http.Cookie{
		Name:     nombreCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   int(duracion.Seconds()),
		HttpOnly: true,
		Secure:   c.segura,
		SameSite: http.SameSiteLaxMode,
	})
}

// borrar le dice al navegador que bote la cookie (MaxAge negativo).
func (c cookies) borrar(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     nombreCookie,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   c.segura,
		SameSite: http.SameSiteLaxMode,
	})
}

// tokenDe lee el token de la cookie; "" si no hay.
func tokenDe(r *http.Request) string {
	c, err := r.Cookie(nombreCookie)
	if err != nil {
		return ""
	}
	return c.Value
}

// Middleware protege las rutas que necesitan sesión.
type Middleware struct {
	svc     *Service
	modoDev bool
}

// NewMiddleware arma el middleware. modoDev = true acepta el header X-Org-ID
// en peticiones sin sesión (solo para desarrollar; ver config.ModoDev).
func NewMiddleware(svc *Service, modoDev bool) *Middleware {
	return &Middleware{svc: svc, modoDev: modoDev}
}

// Requerir envuelve un handler: solo deja pasar peticiones con sesión válida y
// mete la Sesion en el context. Sin sesión responde 401.
//
// Un middleware en Go es solo una función que recibe un http.Handler y
// devuelve otro que hace algo antes (o después) de llamar al original.
func (m *Middleware) Requerir(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if token := tokenDe(r); token != "" {
			sesion, err := m.svc.SesionDeToken(r.Context(), token)
			switch {
			case err == nil:
				// r.WithContext crea una copia de la petición con el context
				// nuevo; los handlers de más adelante la reciben con la sesión.
				next.ServeHTTP(w, r.WithContext(ConSesion(r.Context(), sesion)))
				return
			case !errors.Is(err, errSesionInvalida):
				log.Printf("auth: leyendo sesión: %v", err)
				httpjson.WriteError(w, http.StatusInternalServerError, "error_interno", "algo salió mal, intenta de nuevo")
				return
			}
			// Token vencido o falso: sigue abajo como si no hubiera sesión.
		}

		// Modo desarrollo: el header provisional de antes del login. En
		// producción modoDev es false y este bloque nunca corre.
		if m.modoDev {
			if orgID, err := uuid.Parse(r.Header.Get("X-Org-ID")); err == nil {
				next.ServeHTTP(w, r.WithContext(ConSesion(r.Context(), Sesion{OrgID: orgID})))
				return
			}
		}

		httpjson.WriteError(w, http.StatusUnauthorized, "sin_sesion", "inicia sesión para continuar")
	})
}

// SoloRol deja pasar solo a usuarios con ese rol; a los demás les responde 403.
// Va dentro de Requerir: para cuando corre, la sesión ya está en el context.
//
//	mux.HandleFunc("GET /usuarios", auth.SoloRol(auth.RolAdmin, h.listar))
//
// 401 = "no sé quién eres" (falta sesión). 403 = "sé quién eres, pero no
// puedes hacer esto".
func SoloRol(rol string, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		s, ok := SesionDe(r.Context())
		if !ok || s.UsuarioID == uuid.Nil {
			httpjson.WriteError(w, http.StatusUnauthorized, "sin_sesion", "inicia sesión para continuar")
			return
		}
		if s.Rol != rol {
			httpjson.WriteError(w, http.StatusForbidden, "sin_permiso", "tu rol no permite esta acción")
			return
		}
		next(w, r)
	}
}
