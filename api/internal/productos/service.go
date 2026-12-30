// Reglas de negocio del módulo productos.
//
// El service no sabe nada de HTTP ni de SQL: recibe datos de Go, los valida y
// le pide al repo que los guarde o los lea. Por eso se puede probar sin
// levantar un servidor.
package productos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// Errores que el service puede devolver. El handler los traduce a códigos HTTP
// con errors.Is (ver handler.go).
var (
	ErrNoEncontrado          = errors.New("producto no encontrado")
	ErrSKURepetido           = errors.New("ya existe un producto con ese SKU")
	ErrCodigoBarrasRepetido  = errors.New("ya existe un producto con ese código de barras")
	ErrCategoriaNoEncontrada = errors.New("la categoría no existe")
)

// ErrValidacion junta todos los campos inválidos de una vez, para que quien
// llama pueda corregirlos todos sin ir de a uno.
type ErrValidacion struct {
	Campos map[string]string // campo -> qué tiene de malo
}

func (e *ErrValidacion) Error() string {
	return fmt.Sprintf("datos inválidos: %v", e.Campos)
}

// Producto es como se ve un producto fuera de la base de datos. Es distinto
// del struct que genera sqlc a propósito: así podemos cambiar la base sin
// cambiar lo que devuelve la API, y al revés.
type Producto struct {
	ID           uuid.UUID       `json:"id"`
	CategoriaID  *uuid.UUID      `json:"categoria_id"`
	SKU          string          `json:"sku"`
	Nombre       string          `json:"nombre"`
	Unidad       string          `json:"unidad"`
	Atributos    json.RawMessage `json:"atributos"`
	StockMinimo  float64         `json:"stock_minimo"`
	Proveedor    *string         `json:"proveedor"`
	CodigoBarras *string         `json:"codigo_barras"`
	CreadoEn     time.Time       `json:"creado_en"`
}

// Existencia es cuánto hay de un producto en una sede.
type Existencia struct {
	SedeID        uuid.UUID `json:"sede_id"`
	SedeNombre    string    `json:"sede_nombre"`
	Cantidad      float64   `json:"cantidad"`
	Ubicacion     *string   `json:"ubicacion"`
	ActualizadoEn time.Time `json:"actualizado_en"`
}

// Detalle es un producto con sus existencias por sede (GET /productos/{id}).
type Detalle struct {
	Producto
	Existencias []Existencia `json:"existencias"`
}

// DatosProducto son los campos que se mandan al crear o actualizar.
// Los punteros (*string) permiten distinguir "no viene" (nil) de "vacío".
type DatosProducto struct {
	CategoriaID  *uuid.UUID      `json:"categoria_id"`
	SKU          string          `json:"sku"`
	Nombre       string          `json:"nombre"`
	Unidad       string          `json:"unidad"`
	Atributos    json.RawMessage `json:"atributos"`
	StockMinimo  float64         `json:"stock_minimo"`
	Proveedor    *string         `json:"proveedor"`
	CodigoBarras *string         `json:"codigo_barras"`
}

// Pagina dice qué parte de una lista se pide.
type Pagina struct {
	Numero int // empieza en 1
	Limite int // cuántos por página
}

// Service tiene las reglas de negocio de productos.
type Service struct {
	repo *Repo
}

func NewService(repo *Repo) *Service {
	return &Service{repo: repo}
}

// Crear valida los datos y guarda un producto nuevo.
func (s *Service) Crear(ctx context.Context, orgID uuid.UUID, d DatosProducto) (Producto, error) {
	d, err := s.validar(ctx, orgID, d)
	if err != nil {
		return Producto{}, err
	}
	return s.repo.Crear(ctx, orgID, d)
}

// Actualizar reemplaza todos los campos de un producto (PUT).
func (s *Service) Actualizar(ctx context.Context, orgID, id uuid.UUID, d DatosProducto) (Producto, error) {
	d, err := s.validar(ctx, orgID, d)
	if err != nil {
		return Producto{}, err
	}
	return s.repo.Actualizar(ctx, orgID, id, d)
}

// Detalle devuelve el producto con sus existencias por sede.
func (s *Service) Detalle(ctx context.Context, orgID, id uuid.UUID) (Detalle, error) {
	p, err := s.repo.Obtener(ctx, orgID, id)
	if err != nil {
		return Detalle{}, err
	}
	ex, err := s.repo.Existencias(ctx, orgID, id)
	if err != nil {
		return Detalle{}, err
	}
	return Detalle{Producto: p, Existencias: ex}, nil
}

// PorCodigo busca por SKU o código de barras exacto (lector del kiosco).
func (s *Service) PorCodigo(ctx context.Context, orgID uuid.UUID, codigo string) (Producto, error) {
	return s.repo.ObtenerPorCodigo(ctx, orgID, strings.TrimSpace(codigo))
}

// Listar devuelve una página de productos. Si q trae texto, busca; si no, lista
// todo en orden alfabético.
func (s *Service) Listar(ctx context.Context, orgID uuid.UUID, q string, p Pagina) ([]Producto, error) {
	limite := int32(p.Limite)
	desde := int32((p.Numero - 1) * p.Limite)

	if q = strings.TrimSpace(q); q != "" {
		return s.repo.Buscar(ctx, orgID, q, limite, desde)
	}
	return s.repo.Listar(ctx, orgID, limite, desde)
}

// validar limpia los datos (quita espacios) y revisa las reglas. Devuelve los
// datos limpios o un *ErrValidacion con todos los problemas.
func (s *Service) validar(ctx context.Context, orgID uuid.UUID, d DatosProducto) (DatosProducto, error) {
	campos := map[string]string{}

	d.SKU = strings.TrimSpace(d.SKU)
	d.Nombre = strings.TrimSpace(d.Nombre)
	d.Unidad = strings.TrimSpace(d.Unidad)
	d.Proveedor = limpiarOpcional(d.Proveedor)
	d.CodigoBarras = limpiarOpcional(d.CodigoBarras)

	if d.SKU == "" {
		campos["sku"] = "es obligatorio"
	}
	if d.Nombre == "" {
		campos["nombre"] = "es obligatorio"
	}
	if d.Unidad == "" {
		campos["unidad"] = "es obligatoria (und, caja, litro...)"
	}
	if d.StockMinimo < 0 {
		campos["stock_minimo"] = "no puede ser negativo"
	}

	// Atributos: si no vienen, objeto vacío. Si vienen, tienen que ser un objeto.
	if len(d.Atributos) == 0 || string(d.Atributos) == "null" {
		d.Atributos = json.RawMessage(`{}`)
	}
	var atributos map[string]any
	if err := json.Unmarshal(d.Atributos, &atributos); err != nil {
		campos["atributos"] = `tiene que ser un objeto, por ejemplo {"diametro_mm": 6}`
	}

	// Si el producto tiene categoría, sus atributos se revisan contra el
	// esquema de esa categoría.
	if d.CategoriaID != nil && atributos != nil {
		esquema, err := s.repo.EsquemaCategoria(ctx, orgID, *d.CategoriaID)
		switch {
		case errors.Is(err, ErrCategoriaNoEncontrada):
			campos["categoria_id"] = "la categoría no existe"
		case err != nil:
			return d, err // error de la base: no es culpa de quien llama
		default:
			for campo, problema := range validarAtributos(esquema, atributos) {
				campos["atributos."+campo] = problema
			}
		}
	}

	if len(campos) > 0 {
		return d, &ErrValidacion{Campos: campos}
	}
	return d, nil
}

// limpiarOpcional quita espacios y convierte "" en nil (null en la base).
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
