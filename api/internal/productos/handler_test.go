package productos

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
)

// Tests de integración: prueban las rutas de punta a punta contra un Postgres
// de verdad (con las migraciones ya corridas). Si no hay base, se saltan.
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./...
//
// Cada test crea su propia organización con un id al azar y la borra al final,
// así no choca con otros datos de la base.

type entorno struct {
	srv    *httptest.Server
	pool   *pgxpool.Pool
	orgID  uuid.UUID
	catID  uuid.UUID // categoría "Tornillería" con esquema
	sedeID uuid.UUID
}

func nuevoEntorno(t *testing.T) *entorno {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL no está definida; se salta el test de integración")
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, dbURL)
	if err != nil {
		t.Fatal(err)
	}

	e := &entorno{pool: pool, orgID: uuid.New(), catID: uuid.New(), sedeID: uuid.New()}
	ejecutar(t, pool, `INSERT INTO organizaciones (id, nombre) VALUES ($1, 'Org de prueba')`, e.orgID)
	ejecutar(t, pool, `INSERT INTO sedes (id, org_id, nombre) VALUES ($1, $2, 'Bodega central')`, e.sedeID, e.orgID)
	ejecutar(t, pool, `INSERT INTO categorias (id, org_id, nombre, esquema) VALUES ($1, $2, 'Tornillería', $3)`,
		e.catID, e.orgID, `[
			{"clave": "diametro_mm", "etiqueta": "Diámetro", "tipo": "numero", "requerido": true},
			{"clave": "rosca", "etiqueta": "Rosca", "tipo": "opcion", "opciones": ["normal", "inversa"]}
		]`)

	mux := http.NewServeMux()
	NewHandler(NewService(NewRepo(sqlcdb.New(pool)))).Registrar(mux)
	e.srv = httptest.NewServer(orgDelHeader(mux))

	// t.Cleanup corre al final del test, pase o falle. Se borra en orden
	// inverso porque nada se borra en cascada.
	t.Cleanup(func() {
		e.srv.Close()
		ejecutar(t, pool, `DELETE FROM existencias WHERE org_id = $1`, e.orgID)
		ejecutar(t, pool, `DELETE FROM productos WHERE org_id = $1`, e.orgID)
		ejecutar(t, pool, `DELETE FROM categorias WHERE org_id = $1`, e.orgID)
		ejecutar(t, pool, `DELETE FROM sedes WHERE org_id = $1`, e.orgID)
		ejecutar(t, pool, `DELETE FROM organizaciones WHERE id = $1`, e.orgID)
		pool.Close()
	})
	return e
}

// orgDelHeader hace en los tests lo que el middleware de auth hace en modo
// desarrollo: toma X-Org-ID y mete esa organización en el context. Así estos
// tests prueban productos sin tener que registrar una empresa y hacer login.
func orgDelHeader(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if id, err := uuid.Parse(r.Header.Get("X-Org-ID")); err == nil {
			r = r.WithContext(auth.ConSesion(r.Context(), auth.Sesion{OrgID: id}))
		}
		next.ServeHTTP(w, r)
	})
}

func ejecutar(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), sql, args...); err != nil {
		t.Fatalf("ejecutando %q: %v", sql, err)
	}
}

// pedir hace una petición a la API de prueba y devuelve el código de estado y
// el cuerpo ya convertido a un mapa.
func (e *entorno) pedir(t *testing.T, metodo, ruta string, cuerpo any) (int, map[string]any) {
	t.Helper()
	var buf bytes.Buffer
	if cuerpo != nil {
		if err := json.NewEncoder(&buf).Encode(cuerpo); err != nil {
			t.Fatal(err)
		}
	}
	req, err := http.NewRequest(metodo, e.srv.URL+ruta, &buf)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Org-ID", e.orgID.String())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var out map[string]any
	if err := json.NewDecoder(res.Body).Decode(&out); err != nil {
		t.Fatalf("%s %s: la respuesta no es JSON: %v", metodo, ruta, err)
	}
	return res.StatusCode, out
}

func esperarEstado(t *testing.T, got, want int, cuerpo map[string]any) {
	t.Helper()
	if got != want {
		t.Fatalf("estado %d, esperaba %d; cuerpo: %v", got, want, cuerpo)
	}
}

func TestProductosDePuntaAPunta(t *testing.T) {
	e := nuevoEntorno(t)

	tornillo := map[string]any{
		"categoria_id":  e.catID,
		"sku":           "TOR-M6-20",
		"nombre":        "Tornillo hexagonal M6 x 20",
		"unidad":        "und",
		"atributos":     map[string]any{"diametro_mm": 6, "rosca": "normal"},
		"stock_minimo":  50,
		"codigo_barras": "7700000000017",
	}

	// Crear
	estado, creado := e.pedir(t, "POST", "/productos", tornillo)
	esperarEstado(t, estado, http.StatusCreated, creado)
	id := creado["id"].(string)

	// Crear otro sin categoría, para la búsqueda
	estado, cuerpo := e.pedir(t, "POST", "/productos", map[string]any{
		"sku": "GUA-2020", "nombre": "Guaya de acero 2020", "unidad": "metro",
	})
	esperarEstado(t, estado, http.StatusCreated, cuerpo)

	// Detalle (con existencias)
	ejecutar(t, e.pool, `INSERT INTO existencias (org_id, producto_id, sede_id, cantidad, ubicacion) VALUES ($1, $2, $3, 120, 'C0706')`,
		e.orgID, id, e.sedeID)
	estado, detalle := e.pedir(t, "GET", "/productos/"+id, nil)
	esperarEstado(t, estado, http.StatusOK, detalle)
	if ex := detalle["existencias"].([]any); len(ex) != 1 {
		t.Fatalf("esperaba 1 existencia, obtuve %v", ex)
	}

	// Por código (SKU y código de barras)
	for _, codigo := range []string{"TOR-M6-20", "7700000000017"} {
		estado, cuerpo = e.pedir(t, "GET", "/productos/codigo/"+codigo, nil)
		esperarEstado(t, estado, http.StatusOK, cuerpo)
		if cuerpo["id"] != id {
			t.Fatalf("código %s devolvió otro producto: %v", codigo, cuerpo)
		}
	}

	// Listar
	estado, lista := e.pedir(t, "GET", "/productos?limite=10", nil)
	esperarEstado(t, estado, http.StatusOK, lista)
	if n := len(lista["productos"].([]any)); n != 2 {
		t.Fatalf("esperaba 2 productos, obtuve %d", n)
	}

	// Buscar con errores de escritura
	busquedas := map[string]string{
		"tornilo m6": "TOR-M6-20", // falta una l
		"gualla":     "GUA-2020",  // con ll en vez de y
		"2020":       "GUA-2020",  // parte de la referencia
	}
	for q, skuEsperado := range busquedas {
		estado, lista = e.pedir(t, "GET", "/productos?q="+url.QueryEscape(q), nil)
		esperarEstado(t, estado, http.StatusOK, lista)
		encontrados := lista["productos"].([]any)
		if len(encontrados) == 0 || encontrados[0].(map[string]any)["sku"] != skuEsperado {
			t.Errorf("buscar %q: esperaba %s primero, obtuve %v", q, skuEsperado, encontrados)
		}
	}

	// Actualizar
	tornillo["nombre"] = "Tornillo hexagonal M6 x 20 galvanizado"
	tornillo["atributos"] = map[string]any{"diametro_mm": 6, "rosca": "inversa"}
	estado, cuerpo = e.pedir(t, "PUT", "/productos/"+id, tornillo)
	esperarEstado(t, estado, http.StatusOK, cuerpo)
	if cuerpo["nombre"] != tornillo["nombre"] {
		t.Fatalf("el nombre no se actualizó: %v", cuerpo)
	}
}

func TestProductosErrores(t *testing.T) {
	e := nuevoEntorno(t)

	base := map[string]any{"sku": "PAP-CARTA", "nombre": "Resma papel carta", "unidad": "resma"}
	estado, cuerpo := e.pedir(t, "POST", "/productos", base)
	esperarEstado(t, estado, http.StatusCreated, cuerpo)

	casos := []struct {
		nombre string
		metodo string
		ruta   string
		cuerpo any
		estado int
		codigo string
	}{
		{"SKU repetido", "POST", "/productos", base, http.StatusConflict, "sku_repetido"},
		{"faltan campos", "POST", "/productos", map[string]any{"sku": " "}, http.StatusBadRequest, "datos_invalidos"},
		{"campo desconocido", "POST", "/productos", map[string]any{"nombr": "x"}, http.StatusBadRequest, "json_invalido"},
		{"atributos contra el esquema", "POST", "/productos", map[string]any{
			"categoria_id": e.catID, "sku": "TOR-X", "nombre": "Tornillo", "unidad": "und",
			"atributos": map[string]any{"rosca": "izquierda"},
		}, http.StatusBadRequest, "datos_invalidos"},
		{"categoría que no existe", "POST", "/productos", map[string]any{
			"categoria_id": uuid.New(), "sku": "TOR-Y", "nombre": "Tornillo", "unidad": "und",
		}, http.StatusBadRequest, "datos_invalidos"},
		{"no existe", "GET", "/productos/" + uuid.NewString(), nil, http.StatusNotFound, "no_encontrado"},
		{"id que no es uuid", "GET", "/productos/abc", nil, http.StatusNotFound, "no_encontrado"},
		{"código que no existe", "GET", "/productos/codigo/NADA", nil, http.StatusNotFound, "no_encontrado"},
		{"actualizar uno que no existe", "PUT", "/productos/" + uuid.NewString(), base, http.StatusNotFound, "no_encontrado"},
		{"página inválida", "GET", "/productos?pagina=0", nil, http.StatusBadRequest, "pagina_invalida"},
	}

	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			estado, cuerpo := e.pedir(t, c.metodo, c.ruta, c.cuerpo)
			esperarEstado(t, estado, c.estado, cuerpo)
			if cuerpo["codigo"] != c.codigo {
				t.Errorf("codigo %v, esperaba %q", cuerpo["codigo"], c.codigo)
			}
		})
	}

	// Otra organización no ve los productos de esta.
	t.Run("aislamiento por organización", func(t *testing.T) {
		req, _ := http.NewRequest("GET", e.srv.URL+"/productos/codigo/PAP-CARTA", nil)
		req.Header.Set("X-Org-ID", uuid.NewString())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusNotFound {
			t.Fatalf("otra organización vio el producto: estado %d", res.StatusCode)
		}
	})

	t.Run("sin X-Org-ID", func(t *testing.T) {
		res, err := http.Get(e.srv.URL + "/productos")
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusBadRequest {
			t.Fatalf("estado %d, esperaba 400", res.StatusCode)
		}
	})
}
