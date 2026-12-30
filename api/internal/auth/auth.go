// Autenticación (login, carnet de kiosco) y lectura de la organización de la
// petición.
package auth

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
)

// ErrSinOrganizacion se devuelve cuando no se sabe a qué organización
// pertenece la petición.
var ErrSinOrganizacion = errors.New("falta o es inválido el header X-Org-ID")

// OrgID dice a qué organización pertenece la petición.
//
// PROVISIONAL: mientras no exista el login, la organización llega en el header
// X-Org-ID. Esto NO es seguro: cualquiera puede poner el id de otra
// organización. Sirve solo para desarrollar.
//
// TODO(auth): cuando exista el login, sacar el org_id de la sesión (token o
// cookie) y borrar la lectura del header. Los handlers no tienen que cambiar:
// siguen llamando auth.OrgID(r).
func OrgID(r *http.Request) (uuid.UUID, error) {
	id, err := uuid.Parse(r.Header.Get("X-Org-ID"))
	if err != nil {
		return uuid.Nil, ErrSinOrganizacion
	}
	return id, nil
}
