// Acceso a datos del módulo productos.
//
// El repo envuelve las funciones que genera sqlc (paquete sqlcdb) y hace dos
// traducciones:
//  1. De los structs de sqlc a los structs del módulo (Producto, Existencia).
//  2. De los errores de Postgres a los errores del módulo (ErrNoEncontrado,
//     ErrSKURepetido...). Así el service no tiene que saber nada de pgx.
package productos

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Repo guarda y lee productos en Postgres.
type Repo struct {
	q *sqlcdb.Queries
}

func NewRepo(q *sqlcdb.Queries) *Repo {
	return &Repo{q: q}
}

func (r *Repo) Crear(ctx context.Context, orgID uuid.UUID, d DatosProducto) (Producto, error) {
	fila, err := r.q.CrearProducto(ctx, sqlcdb.CrearProductoParams{
		OrgID:        orgID,
		CategoriaID:  d.CategoriaID,
		Sku:          d.SKU,
		Nombre:       d.Nombre,
		Unidad:       d.Unidad,
		Atributos:    d.Atributos,
		StockMinimo:  d.StockMinimo,
		Proveedor:    d.Proveedor,
		CodigoBarras: d.CodigoBarras,
	})
	if err != nil {
		return Producto{}, traducirError(err)
	}
	return aProducto(fila), nil
}

func (r *Repo) Obtener(ctx context.Context, orgID, id uuid.UUID) (Producto, error) {
	fila, err := r.q.ObtenerProducto(ctx, sqlcdb.ObtenerProductoParams{OrgID: orgID, ID: id})
	if err != nil {
		return Producto{}, traducirError(err)
	}
	return aProducto(fila), nil
}

func (r *Repo) ObtenerPorCodigo(ctx context.Context, orgID uuid.UUID, codigo string) (Producto, error) {
	fila, err := r.q.ObtenerProductoPorCodigo(ctx, sqlcdb.ObtenerProductoPorCodigoParams{OrgID: orgID, Codigo: codigo})
	if err != nil {
		return Producto{}, traducirError(err)
	}
	return aProducto(fila), nil
}

func (r *Repo) Listar(ctx context.Context, orgID uuid.UUID, limite, desde int32) ([]Producto, error) {
	filas, err := r.q.ListarProductos(ctx, sqlcdb.ListarProductosParams{OrgID: orgID, Limite: limite, Desde: desde})
	if err != nil {
		return nil, err
	}
	return aProductos(filas), nil
}

func (r *Repo) Buscar(ctx context.Context, orgID uuid.UUID, q string, limite, desde int32) ([]Producto, error) {
	filas, err := r.q.BuscarProductos(ctx, sqlcdb.BuscarProductosParams{OrgID: orgID, Q: q, Limite: limite, Desde: desde})
	if err != nil {
		return nil, err
	}
	return aProductos(filas), nil
}

func (r *Repo) Actualizar(ctx context.Context, orgID, id uuid.UUID, d DatosProducto) (Producto, error) {
	fila, err := r.q.ActualizarProducto(ctx, sqlcdb.ActualizarProductoParams{
		OrgID:        orgID,
		ID:           id,
		CategoriaID:  d.CategoriaID,
		Sku:          d.SKU,
		Nombre:       d.Nombre,
		Unidad:       d.Unidad,
		Atributos:    d.Atributos,
		StockMinimo:  d.StockMinimo,
		Proveedor:    d.Proveedor,
		CodigoBarras: d.CodigoBarras,
	})
	if err != nil {
		return Producto{}, traducirError(err)
	}
	return aProducto(fila), nil
}

func (r *Repo) Existencias(ctx context.Context, orgID, productoID uuid.UUID) ([]Existencia, error) {
	filas, err := r.q.ExistenciasDeProducto(ctx, sqlcdb.ExistenciasDeProductoParams{OrgID: orgID, ProductoID: productoID})
	if err != nil {
		return nil, err
	}
	// make con largo 0 (y no "var ex []Existencia") para que el JSON sea []
	// y no null cuando no hay existencias.
	ex := make([]Existencia, 0, len(filas))
	for _, f := range filas {
		ex = append(ex, Existencia{
			SedeID:        f.SedeID,
			SedeNombre:    f.SedeNombre,
			Cantidad:      f.Cantidad,
			Ubicacion:     f.Ubicacion,
			ActualizadoEn: f.ActualizadoEn,
		})
	}
	return ex, nil
}

func (r *Repo) EsquemaCategoria(ctx context.Context, orgID, categoriaID uuid.UUID) ([]CampoEsquema, error) {
	crudo, err := r.q.ObtenerEsquemaCategoria(ctx, sqlcdb.ObtenerEsquemaCategoriaParams{OrgID: orgID, ID: categoriaID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrCategoriaNoEncontrada
	}
	if err != nil {
		return nil, err
	}
	var esquema []CampoEsquema
	if err := json.Unmarshal(crudo, &esquema); err != nil {
		return nil, err
	}
	return esquema, nil
}

// Códigos de error de Postgres que nos interesan.
// Lista completa: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	codigoUnicoRepetido = "23505" // unique_violation
	codigoLlaveForanea  = "23503" // foreign_key_violation
)

// traducirError convierte errores de pgx/Postgres en errores del módulo.
// Si no reconoce el error, lo devuelve tal cual (el handler responde 500).
func traducirError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoEncontrado
	}

	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case codigoUnicoRepetido:
			// Postgres dice qué restricción falló. Estos nombres los inventó
			// Postgres solo, a partir de UNIQUE (org_id, sku) y
			// UNIQUE (org_id, codigo_barras) en la migración.
			switch pgErr.ConstraintName {
			case "productos_org_id_sku_key":
				return ErrSKURepetido
			case "productos_org_id_codigo_barras_key":
				return ErrCodigoBarrasRepetido
			}
		case codigoLlaveForanea:
			// El service ya revisa que la categoría exista, pero si alguien la
			// borra justo en medio, la base nos protege igual.
			return ErrCategoriaNoEncontrada
		}
	}
	return err
}

func aProducto(f sqlcdb.Producto) Producto {
	return Producto{
		ID:           f.ID,
		CategoriaID:  f.CategoriaID,
		SKU:          f.Sku,
		Nombre:       f.Nombre,
		Unidad:       f.Unidad,
		Atributos:    json.RawMessage(f.Atributos),
		StockMinimo:  f.StockMinimo,
		Proveedor:    f.Proveedor,
		CodigoBarras: f.CodigoBarras,
		CreadoEn:     f.CreadoEn,
	}
}

func aProductos(filas []sqlcdb.Producto) []Producto {
	productos := make([]Producto, 0, len(filas))
	for _, f := range filas {
		productos = append(productos, aProducto(f))
	}
	return productos
}
