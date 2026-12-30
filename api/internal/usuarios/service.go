// Reglas de negocio de la gestión de usuarios: solo el admin crea, lista y
// desactiva, y siempre dentro de su propia organización.
package usuarios

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
)

var (
	ErrNoEncontrado     = errors.New("usuario no encontrado")
	ErrDesactivarseSolo = errors.New("no puedes desactivar tu propio usuario")
)

// ErrValidacion junta todos los campos inválidos.
type ErrValidacion struct {
	Campos map[string]string
}

func (e *ErrValidacion) Error() string {
	return fmt.Sprintf("datos inválidos: %v", e.Campos)
}

// Usuario es como se ve un usuario en la API. No tiene la contraseña ni su
// hash: esos nunca salen de la base.
//
// Los campos están en el mismo orden y con los mismos tipos que las filas que
// genera sqlc, por eso el repo puede convertir con Usuario(fila).
type Usuario struct {
	ID       uuid.UUID  `json:"id"`
	OrgID    uuid.UUID  `json:"org_id"`
	SedeID   *uuid.UUID `json:"sede_id"`
	Nombre   string     `json:"nombre"`
	Carnet   *string    `json:"carnet"`
	Rol      string     `json:"rol"`
	Correo   *string    `json:"correo"`
	Activo   bool       `json:"activo"`
	CreadoEn time.Time  `json:"creado_en"`
}

// DatosUsuario es el cuerpo de POST /usuarios.
type DatosUsuario struct {
	Nombre     string     `json:"nombre"`
	Correo     *string    `json:"correo"`     // opcional para operarios que solo usan carnet
	Contrasena *string    `json:"contrasena"` // obligatoria si hay correo
	Rol        string     `json:"rol"`
	SedeID     *uuid.UUID `json:"sede_id"` // obligatoria para operarios
	Carnet     *string    `json:"carnet"`
}

type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

func (s *Service) Crear(ctx context.Context, orgID uuid.UUID, d DatosUsuario) (Usuario, error) {
	nuevo, err := validar(d)
	if err != nil {
		return Usuario{}, err
	}
	return s.repo.Crear(ctx, orgID, nuevo)
}

func (s *Service) Listar(ctx context.Context, orgID uuid.UUID) ([]Usuario, error) {
	return s.repo.Listar(ctx, orgID)
}

// Desactivar no deja que el admin se desactive a sí mismo: si es el único
// admin, la empresa quedaría sin nadie que la pueda administrar.
func (s *Service) Desactivar(ctx context.Context, orgID, quien, id uuid.UUID) (Usuario, error) {
	if quien == id {
		return Usuario{}, ErrDesactivarseSolo
	}
	return s.repo.Desactivar(ctx, orgID, id)
}

func validar(d DatosUsuario) (usuarioNuevo, error) {
	campos := map[string]string{}
	n := usuarioNuevo{
		Nombre: strings.TrimSpace(d.Nombre),
		Rol:    d.Rol,
		SedeID: d.SedeID,
		Carnet: limpiarOpcional(d.Carnet),
	}

	if n.Nombre == "" {
		campos["nombre"] = "es obligatorio"
	}
	switch n.Rol {
	case auth.RolAdmin:
	case auth.RolOperario:
		if n.SedeID == nil {
			campos["sede_id"] = "un operario tiene que tener sede"
		}
	default:
		campos["rol"] = "tiene que ser admin u operario"
	}

	if correo := limpiarOpcional(d.Correo); correo != nil {
		c, err := auth.NormalizarCorreo(*correo)
		if err != nil {
			campos["correo"] = err.Error()
		}
		n.Correo = &c
		if d.Contrasena == nil {
			campos["contrasena"] = "es obligatoria si el usuario tiene correo"
		} else if problema := auth.ValidarContrasena(*d.Contrasena); problema != "" {
			campos["contrasena"] = problema
		}
	} else {
		if d.Contrasena != nil {
			campos["contrasena"] = "solo se usa junto con un correo"
		}
		if n.Rol == auth.RolAdmin {
			campos["correo"] = "un admin tiene que tener correo"
		}
		if n.Carnet == nil {
			campos["carnet"] = "sin correo, el usuario necesita carnet para poder entrar"
		}
	}

	if len(campos) > 0 {
		return usuarioNuevo{}, &ErrValidacion{Campos: campos}
	}

	if n.Correo != nil {
		hash, err := auth.HashContrasena(*d.Contrasena)
		if err != nil {
			return usuarioNuevo{}, err
		}
		n.ContrasenaHash = &hash
	}
	return n, nil
}

func limpiarOpcional(s *string) *string {
	if s == nil {
		return nil
	}
	t := strings.TrimSpace(*s)
	if t == "" {
		return nil
	}
	return &t
}
