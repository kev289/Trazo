// Package auth tiene el registro de empresas, el login con sesiones y las
// funciones para saber quién hace cada petición.
//
// Cómo encaja todo:
//
//	navegador --cookie--> Middleware.Requerir --context--> handler de cualquier módulo
//	                      (valida la sesión)               (auth.OrgID, auth.UsuarioID...)
//
// El middleware es el único que lee la cookie. Los handlers de los demás
// módulos nunca tocan cookies ni tokens: le preguntan a este paquete quién es
// el usuario, y este paquete lo saca del context de la petición.
package auth

import (
	"context"
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// Roles que existen (los mismos del CHECK de la tabla usuarios).
const (
	RolAdmin    = "admin"
	RolOperario = "operario"
)

// ErrSinOrganizacion se devuelve cuando no se sabe a qué organización
// pertenece la petición.
var ErrSinOrganizacion = errors.New("no se sabe a qué organización pertenece la petición")

// ErrSinSesion se devuelve cuando la petición no trae un usuario con sesión
// (por ejemplo, llegó solo con el header X-Org-ID en modo desarrollo).
var ErrSinSesion = errors.New("no hay un usuario con sesión iniciada")

// Sesion es lo que el middleware deja en el context de cada petición.
type Sesion struct {
	UsuarioID uuid.UUID // uuid.Nil si la petición llegó solo con X-Org-ID (modo dev)
	OrgID     uuid.UUID
	Rol       string     // "admin" u "operario"
	SedeID    *uuid.UUID // nil para un admin de todas las sedes
}

// claveSesion es la llave con la que guardamos la Sesion en el context.
// Es un tipo propio y sin exportar: así ningún otro paquete puede pisar ni
// leer ese valor por accidente usando la misma llave.
type claveSesion struct{}

// ConSesion devuelve un context que lleva la sesión adentro.
//
// En producción solo lo llama el middleware. También sirve en los tests de
// otros módulos para simular un usuario sin hacer login:
//
//	r = r.WithContext(auth.ConSesion(r.Context(), auth.Sesion{...}))
func ConSesion(ctx context.Context, s Sesion) context.Context {
	return context.WithValue(ctx, claveSesion{}, s)
}

// SesionDe saca la sesión del context. ok es false si no hay.
func SesionDe(ctx context.Context) (Sesion, bool) {
	s, ok := ctx.Value(claveSesion{}).(Sesion)
	return s, ok
}

// OrgID dice a qué organización pertenece la petición.
//
// La firma es la misma de antes del login, así que los handlers no cambian.
// Lo que cambió es de dónde sale el dato: ahora del context que llena el
// middleware (con la sesión, o con el header X-Org-ID solo en modo desarrollo).
func OrgID(r *http.Request) (uuid.UUID, error) {
	s, ok := SesionDe(r.Context())
	if !ok || s.OrgID == uuid.Nil {
		return uuid.Nil, ErrSinOrganizacion
	}
	return s.OrgID, nil
}

// UsuarioID dice qué usuario hace la petición. Lo necesita, por ejemplo,
// movimientos para llenar usuario_id.
func UsuarioID(r *http.Request) (uuid.UUID, error) {
	s, ok := SesionDe(r.Context())
	if !ok || s.UsuarioID == uuid.Nil {
		return uuid.Nil, ErrSinSesion
	}
	return s.UsuarioID, nil
}

// Rol devuelve el rol del usuario ("admin" u "operario").
func Rol(r *http.Request) (string, error) {
	s, ok := SesionDe(r.Context())
	if !ok || s.UsuarioID == uuid.Nil {
		return "", ErrSinSesion
	}
	return s.Rol, nil
}

// SedeID devuelve la sede del usuario. nil significa "todas las sedes" (admin
// sin sede fija). Un operario siempre tiene sede: la base lo exige.
func SedeID(r *http.Request) (*uuid.UUID, error) {
	s, ok := SesionDe(r.Context())
	if !ok || s.UsuarioID == uuid.Nil {
		return nil, ErrSinSesion
	}
	return s.SedeID, nil
}
