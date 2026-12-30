// Capa HTTP del módulo productos: lee la petición, llama al service y responde JSON.
//
// El handler no tiene reglas de negocio. Su trabajo es:
//  1. Sacar los datos de la petición (ruta, query, cuerpo, headers).
//  2. Llamar al service.
//  3. Convertir el resultado (o el error) en una respuesta HTTP.
package productos

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/httpjson"
)

const (
	limitePorDefecto = 50
	limiteMaximo     = 100
	paginaMaxima     = 100_000 // tope para que (pagina-1)*limite no se desborde
)

// Handler expone las rutas HTTP de productos.
type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

// Registrar agrega las rutas de productos al ServeMux.
//
// Desde Go 1.22 el patrón puede llevar el método ("GET ") y comodines
// ("{id}"). Si llega un método que la ruta no tiene, el ServeMux responde
// 405 solo; si la ruta no existe, 404.
func (h *Handler) Registrar(mux *http.ServeMux) {
	mux.HandleFunc("GET /productos", h.listar)
	mux.HandleFunc("POST /productos", h.crear)
	mux.HandleFunc("GET /productos/{id}", h.detalle)
	mux.HandleFunc("PUT /productos/{id}", h.actualizar)
	mux.HandleFunc("GET /productos/codigo/{codigo}", h.porCodigo)
}

// GET /productos?q=tornillo&pagina=1&limite=50
func (h *Handler) listar(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgDe(w, r)
	if !ok {
		return
	}

	pagina, err := leerPagina(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "pagina_invalida", err.Error())
		return
	}

	productos, err := h.svc.Listar(r.Context(), orgID, r.URL.Query().Get("q"), pagina)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, map[string]any{
		"productos": productos,
		"pagina":    pagina.Numero,
		"limite":    pagina.Limite,
	})
}

// POST /productos
func (h *Handler) crear(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgDe(w, r)
	if !ok {
		return
	}

	var datos DatosProducto
	if err := httpjson.Decode(w, r, &datos); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "json_invalido", err.Error())
		return
	}

	p, err := h.svc.Crear(r.Context(), orgID, datos)
	if err != nil {
		responderError(w, err)
		return
	}
	// 201 Created: se creó algo nuevo. Location dice dónde quedó.
	w.Header().Set("Location", "/productos/"+p.ID.String())
	httpjson.Write(w, http.StatusCreated, p)
}

// GET /productos/{id}
func (h *Handler) detalle(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgDe(w, r)
	if !ok {
		return
	}
	id, ok := idDe(w, r)
	if !ok {
		return
	}

	d, err := h.svc.Detalle(r.Context(), orgID, id)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, d)
}

// PUT /productos/{id}
func (h *Handler) actualizar(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgDe(w, r)
	if !ok {
		return
	}
	id, ok := idDe(w, r)
	if !ok {
		return
	}

	var datos DatosProducto
	if err := httpjson.Decode(w, r, &datos); err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "json_invalido", err.Error())
		return
	}

	p, err := h.svc.Actualizar(r.Context(), orgID, id, datos)
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

// GET /productos/codigo/{codigo}
func (h *Handler) porCodigo(w http.ResponseWriter, r *http.Request) {
	orgID, ok := orgDe(w, r)
	if !ok {
		return
	}

	p, err := h.svc.PorCodigo(r.Context(), orgID, r.PathValue("codigo"))
	if err != nil {
		responderError(w, err)
		return
	}
	httpjson.Write(w, http.StatusOK, p)
}

// responderError traduce los errores del service a códigos HTTP. Es el único
// lugar donde se decide qué error es 400, 404, 409 o 500.
func responderError(w http.ResponseWriter, err error) {
	// errors.As saca el *ErrValidacion aunque venga envuelto en otro error.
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
	case errors.Is(err, ErrSKURepetido):
		httpjson.WriteError(w, http.StatusConflict, "sku_repetido", err.Error())
	case errors.Is(err, ErrCodigoBarrasRepetido):
		httpjson.WriteError(w, http.StatusConflict, "codigo_barras_repetido", err.Error())
	case errors.Is(err, ErrCategoriaNoEncontrada):
		httpjson.WriteError(w, http.StatusBadRequest, "categoria_no_encontrada", err.Error())
	default:
		// Error inesperado (por ejemplo, se cayó la base). El detalle va al
		// log del servidor y no al cliente, porque puede tener datos internos.
		log.Printf("productos: error inesperado: %v", err)
		httpjson.WriteError(w, http.StatusInternalServerError, "error_interno", "algo salió mal, intenta de nuevo")
	}
}

// orgDe lee la organización de la petición. Si no puede, ya responde 400 y
// devuelve ok=false para que el handler termine ahí.
func orgDe(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	orgID, err := auth.OrgID(r)
	if err != nil {
		httpjson.WriteError(w, http.StatusBadRequest, "sin_organizacion", err.Error())
		return uuid.Nil, false
	}
	return orgID, true
}

// idDe lee el {id} de la ruta. Un id que no es UUID no puede existir: 404.
func idDe(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		httpjson.WriteError(w, http.StatusNotFound, "no_encontrado", ErrNoEncontrado.Error())
		return uuid.Nil, false
	}
	return id, true
}

// leerPagina lee ?pagina= y ?limite= con valores por defecto y un tope.
func leerPagina(r *http.Request) (Pagina, error) {
	p := Pagina{Numero: 1, Limite: limitePorDefecto}
	query := r.URL.Query()

	if v := query.Get("pagina"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > paginaMaxima {
			return p, errors.New("pagina tiene que ser un número entre 1 y 100000")
		}
		p.Numero = n
	}
	if v := query.Get("limite"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > limiteMaximo {
			return p, errors.New("limite tiene que ser un número entre 1 y 100")
		}
		p.Limite = n
	}
	return p, nil
}
