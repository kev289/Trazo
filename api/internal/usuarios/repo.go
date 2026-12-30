// Acceso a datos del módulo usuarios.
package usuarios

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo guarda y lee usuarios. Recibe el pool porque desactivar usa una
// transacción (usuario + sus sesiones).
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// usuarioNuevo son los datos ya validados, con el hash en vez de la contraseña.
type usuarioNuevo struct {
	Nombre         string
	Correo         *string
	ContrasenaHash *string
	Rol            string
	SedeID         *uuid.UUID
	Carnet         *string
}

func (r *Repo) Crear(ctx context.Context, orgID uuid.UUID, d usuarioNuevo) (Usuario, error) {
	f, err := r.q.CrearUsuario(ctx, sqlcdb.CrearUsuarioParams{
		OrgID:          orgID,
		SedeID:         d.SedeID,
		Nombre:         d.Nombre,
		Carnet:         d.Carnet,
		Rol:            d.Rol,
		Correo:         d.Correo,
		ContrasenaHash: d.ContrasenaHash,
	})
	if err != nil {
		return Usuario{}, auth.TraducirErrorUsuario(err)
	}
	return Usuario(f), nil
}

func (r *Repo) Listar(ctx context.Context, orgID uuid.UUID) ([]Usuario, error) {
	filas, err := r.q.ListarUsuarios(ctx, orgID)
	if err != nil {
		return nil, err
	}
	usuarios := make([]Usuario, 0, len(filas))
	for _, f := range filas {
		usuarios = append(usuarios, Usuario(f))
	}
	return usuarios, nil
}

// Desactivar marca al usuario como inactivo y borra todas sus sesiones, en una
// transacción. Así, si un operario se va de la empresa, queda fuera al
// instante y no cuando se le venza la sesión.
func (r *Repo) Desactivar(ctx context.Context, orgID, id uuid.UUID) (Usuario, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return Usuario{}, err
	}
	defer tx.Rollback(ctx)
	q := r.q.WithTx(tx)

	// El WHERE lleva org_id: un admin de la empresa A que mande el id de un
	// usuario de la empresa B recibe "no encontrado", igual que un id inventado.
	f, err := q.DesactivarUsuario(ctx, sqlcdb.DesactivarUsuarioParams{OrgID: orgID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Usuario{}, ErrNoEncontrado
	}
	if err != nil {
		return Usuario{}, err
	}
	if err := q.BorrarSesionesDeUsuario(ctx, sqlcdb.BorrarSesionesDeUsuarioParams{OrgID: orgID, UsuarioID: id}); err != nil {
		return Usuario{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Usuario{}, err
	}
	return Usuario(f), nil
}
