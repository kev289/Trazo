// Acceso a datos del módulo auth.
//
// A diferencia de productos, este repo recibe el pool y no solo las Queries,
// porque el registro necesita una transacción (ver RegistrarEmpresa).
package auth

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo guarda y lee organizaciones, credenciales y sesiones en Postgres.
type Repo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewRepo(pool *pgxpool.Pool) *Repo {
	return &Repo{pool: pool, q: sqlcdb.New(pool)}
}

// registroLimpio son los datos del registro ya validados y con la contraseña
// convertida en hash. El repo nunca ve la contraseña original.
type registroLimpio struct {
	Empresa        string
	Sede           string
	Nombre         string
	Correo         string
	ContrasenaHash string
}

// RegistrarEmpresa crea la organización, su primera sede y el usuario admin en
// UNA transacción: o se crean las tres cosas o no se crea ninguna. Sin la
// transacción, si falla el usuario (por ejemplo, el correo ya existe) quedaría
// una organización huérfana sin nadie que pueda entrar.
func (r *Repo) RegistrarEmpresa(ctx context.Context, d registroLimpio) (orgID, usuarioID uuid.UUID, err error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	// Si algo sale mal antes del Commit, Rollback deshace todo. Después de un
	// Commit exitoso, Rollback no hace nada, así que es seguro dejarlo con defer.
	defer tx.Rollback(ctx)

	// WithTx da unas Queries que corren dentro de la transacción.
	q := r.q.WithTx(tx)

	org, err := q.CrearOrganizacion(ctx, d.Empresa)
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("creando organización: %w", err)
	}
	if _, err := q.CrearSede(ctx, sqlcdb.CrearSedeParams{OrgID: org.ID, Nombre: d.Sede}); err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("creando sede: %w", err)
	}
	u, err := q.CrearUsuario(ctx, sqlcdb.CrearUsuarioParams{
		OrgID:          org.ID,
		SedeID:         nil, // el admin que registra la empresa ve todas las sedes
		Nombre:         d.Nombre,
		Rol:            RolAdmin,
		Correo:         &d.Correo,
		ContrasenaHash: &d.ContrasenaHash,
	})
	if err != nil {
		return uuid.Nil, uuid.Nil, TraducirErrorUsuario(err)
	}

	if err := tx.Commit(ctx); err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	return org.ID, u.ID, nil
}

// credenciales es lo mínimo para revisar un login.
type credenciales struct {
	UsuarioID      uuid.UUID
	OrgID          uuid.UUID
	ContrasenaHash string
	Activo         bool
}

var errCorreoNoExiste = errors.New("correo no registrado")

func (r *Repo) Credenciales(ctx context.Context, correo string) (credenciales, error) {
	f, err := r.q.ObtenerCredenciales(ctx, &correo)
	if errors.Is(err, pgx.ErrNoRows) {
		return credenciales{}, errCorreoNoExiste
	}
	if err != nil {
		return credenciales{}, err
	}
	c := credenciales{UsuarioID: f.ID, OrgID: f.OrgID, Activo: f.Activo}
	if f.ContrasenaHash != nil {
		c.ContrasenaHash = *f.ContrasenaHash
	}
	return c, nil
}

func (r *Repo) CrearSesion(ctx context.Context, tokenHash []byte, orgID, usuarioID uuid.UUID, expira time.Time) error {
	return r.q.CrearSesion(ctx, sqlcdb.CrearSesionParams{
		TokenHash: tokenHash,
		OrgID:     orgID,
		UsuarioID: usuarioID,
		ExpiraEn:  expira,
	})
}

var errSesionInvalida = errors.New("sesión inválida o vencida")

func (r *Repo) Sesion(ctx context.Context, tokenHash []byte) (Sesion, error) {
	f, err := r.q.ObtenerSesion(ctx, tokenHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return Sesion{}, errSesionInvalida
	}
	if err != nil {
		return Sesion{}, err
	}
	return Sesion{UsuarioID: f.UsuarioID, OrgID: f.OrgID, Rol: f.Rol, SedeID: f.SedeID}, nil
}

func (r *Repo) BorrarSesion(ctx context.Context, tokenHash []byte) error {
	return r.q.BorrarSesion(ctx, tokenHash)
}

func (r *Repo) BorrarSesionesVencidas(ctx context.Context) error {
	return r.q.BorrarSesionesVencidas(ctx)
}

func (r *Repo) Perfil(ctx context.Context, orgID, usuarioID uuid.UUID) (Perfil, error) {
	f, err := r.q.ObtenerPerfil(ctx, sqlcdb.ObtenerPerfilParams{OrgID: orgID, UsuarioID: usuarioID})
	if err != nil {
		return Perfil{}, err
	}
	p := Perfil{
		Usuario:      UsuarioPerfil{ID: f.ID, Nombre: f.Nombre, Correo: f.Correo, Rol: f.Rol, SedeID: f.SedeID},
		Organizacion: Referencia{ID: f.OrgID, Nombre: f.OrgNombre},
	}
	if f.SedeID != nil && f.SedeNombre != nil {
		p.Sede = &Referencia{ID: *f.SedeID, Nombre: *f.SedeNombre}
	}
	return p, nil
}

// Errores al guardar un usuario. Están aquí (y exportados) porque los usan el
// registro y también el módulo usuarios.
var (
	ErrCorreoEnUso      = errors.New("ese correo ya tiene una cuenta en Trazo")
	ErrCarnetRepetido   = errors.New("ya existe un usuario con ese carnet")
	ErrSedeNoEncontrada = errors.New("la sede no existe")
)

// TraducirErrorUsuario convierte los errores de Postgres al insertar un usuario
// en errores con sentido. Los nombres de las restricciones salen de las
// migraciones 0002 y 0003.
func TraducirErrorUsuario(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch {
		case pgErr.Code == "23505" && pgErr.ConstraintName == "usuarios_correo_unico":
			return ErrCorreoEnUso
		case pgErr.Code == "23505" && pgErr.ConstraintName == "usuarios_org_id_carnet_key":
			return ErrCarnetRepetido
		case pgErr.Code == "23503": // llave foránea: la sede no es de esta organización
			return ErrSedeNoEncontrada
		}
	}
	return err
}
