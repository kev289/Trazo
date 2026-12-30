package auth_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/productos"
	"github.com/kev289/trazo/api/internal/usuarios"
)

// Tests de integración de auth y usuarios contra un Postgres de verdad (con
// las migraciones corridas). Se saltan si no hay base:
//
//	export TRAZO_TEST_DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
//	go test ./...
//
// El servidor se arma igual que en cmd/server/main.go, con modo dev APAGADO,
// así también se prueba que el header X-Org-ID no abre nada en producción.

const contrasena = "clave-segura-123"

type servidor struct {
	srv  *httptest.Server
	pool *pgxpool.Pool
}

func nuevoServidor(t *testing.T) *servidor {
	t.Helper()
	dbURL := os.Getenv("TRAZO_TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TRAZO_TEST_DATABASE_URL no está definida; se salta el test de integración")
	}
	pool, err := db.Connect(context.Background(), dbURL)
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	protegido := http.NewServeMux()
	svc := auth.NewService(auth.NewRepo(pool))
	// Cookie sin Secure porque httptest usa http y no https.
	auth.NewHandler(svc, false).Registrar(mux, protegido)
	usuarios.NewHandler(usuarios.NewService(usuarios.NewRepo(pool))).Registrar(protegido)
	productos.NewHandler(productos.NewService(productos.NewRepo(sqlcdb.New(pool)))).Registrar(protegido)
	mux.Handle("/", auth.NewMiddleware(svc, false).Requerir(protegido))

	s := &servidor{srv: httptest.NewServer(mux), pool: pool}
	t.Cleanup(func() {
		s.srv.Close()
		pool.Close()
	})
	return s
}

// cliente es un "navegador": guarda las cookies entre peticiones (cookiejar).
type cliente struct {
	t    *testing.T
	base string
	http *http.Client
}

func (s *servidor) nuevoCliente(t *testing.T) *cliente {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &cliente{t: t, base: s.srv.URL, http: &http.Client{Jar: jar}}
}

// pedir hace la petición y devuelve el estado y el cuerpo JSON.
func (c *cliente) pedir(metodo, ruta string, cuerpo any, headers ...string) (int, map[string]any) {
	c.t.Helper()
	var buf bytes.Buffer
	if cuerpo != nil {
		if err := json.NewEncoder(&buf).Encode(cuerpo); err != nil {
			c.t.Fatal(err)
		}
	}
	req, err := http.NewRequest(metodo, c.base+ruta, &buf)
	if err != nil {
		c.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out) // 204 no trae cuerpo
	return res.StatusCode, out
}

func esperar(t *testing.T, obtenido, esperado int, cuerpo map[string]any) {
	t.Helper()
	if obtenido != esperado {
		t.Fatalf("estado %d, esperaba %d. Cuerpo: %v", obtenido, esperado, cuerpo)
	}
}

// correoNuevo inventa un correo distinto en cada test para no chocar.
func correoNuevo() string {
	return "prueba-" + uuid.NewString()[:8] + "@ejemplo.test"
}

// empresa registra una empresa nueva y devuelve el cliente ya con sesión, el
// id de la organización y el de su sede. La borra al terminar el test.
func (s *servidor) empresa(t *testing.T, nombre string) (*cliente, string, string) {
	t.Helper()
	c := s.nuevoCliente(t)
	estado, cuerpo := c.pedir("POST", "/auth/registro", map[string]any{
		"empresa":    nombre,
		"sede":       "Bodega central",
		"nombre":     "Admin de " + nombre,
		"correo":     correoNuevo(),
		"contrasena": contrasena,
	})
	esperar(t, estado, http.StatusCreated, cuerpo)
	orgID := cuerpo["organizacion"].(map[string]any)["id"].(string)

	var sedeID string
	if err := s.pool.QueryRow(context.Background(), `SELECT id FROM sedes WHERE org_id = $1`, orgID).Scan(&sedeID); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx := context.Background()
		for _, sql := range []string{
			`DELETE FROM sesiones WHERE org_id = $1`,
			`DELETE FROM productos WHERE org_id = $1`,
			`DELETE FROM usuarios WHERE org_id = $1`,
			`DELETE FROM sedes WHERE org_id = $1`,
			`DELETE FROM organizaciones WHERE id = $1`,
		} {
			if _, err := s.pool.Exec(ctx, sql, orgID); err != nil {
				t.Errorf("limpiando %q: %v", sql, err)
			}
		}
	})
	return c, orgID, sedeID
}

func TestRegistroLoginLogout(t *testing.T) {
	s := nuevoServidor(t)
	admin, orgID, _ := s.empresa(t, "Ferretería Prueba")

	t.Run("el registro deja la sesión iniciada", func(t *testing.T) {
		estado, cuerpo := admin.pedir("GET", "/me", nil)
		esperar(t, estado, http.StatusOK, cuerpo)
		u := cuerpo["usuario"].(map[string]any)
		if u["rol"] != "admin" || cuerpo["organizacion"].(map[string]any)["id"] != orgID {
			t.Fatalf("perfil inesperado: %v", cuerpo)
		}
		if cuerpo["sede"] != nil {
			t.Fatalf("el admin del registro ve todas las sedes, sede debería ser null: %v", cuerpo["sede"])
		}
	})

	t.Run("la contraseña se guarda como hash bcrypt", func(t *testing.T) {
		var hash string
		err := s.pool.QueryRow(context.Background(),
			`SELECT contrasena_hash FROM usuarios WHERE org_id = $1`, orgID).Scan(&hash)
		if err != nil {
			t.Fatal(err)
		}
		if hash == contrasena || len(hash) < 50 || hash[:4] != "$2a$" {
			t.Fatalf("no parece un hash bcrypt: %q", hash)
		}
	})

	t.Run("logout cierra la sesión", func(t *testing.T) {
		estado, cuerpo := admin.pedir("POST", "/auth/logout", nil)
		esperar(t, estado, http.StatusNoContent, cuerpo)
		estado, cuerpo = admin.pedir("GET", "/me", nil)
		esperar(t, estado, http.StatusUnauthorized, cuerpo)
	})

	t.Run("registro con datos inválidos", func(t *testing.T) {
		estado, cuerpo := s.nuevoCliente(t).pedir("POST", "/auth/registro", map[string]any{
			"empresa": " ", "nombre": "Ana", "correo": "no-es-correo", "contrasena": "corta",
		})
		esperar(t, estado, http.StatusBadRequest, cuerpo)
		detalles := cuerpo["detalles"].(map[string]any)
		for _, campo := range []string{"empresa", "correo", "contrasena"} {
			if detalles[campo] == nil {
				t.Errorf("faltó el error de %q: %v", campo, detalles)
			}
		}
	})
}

func TestLogin(t *testing.T) {
	s := nuevoServidor(t)
	c := s.nuevoCliente(t)
	correo := correoNuevo()
	estado, cuerpo := c.pedir("POST", "/auth/registro", map[string]any{
		"empresa": "Barbería Prueba", "nombre": "Dueña", "correo": correo, "contrasena": contrasena,
	})
	esperar(t, estado, http.StatusCreated, cuerpo)
	orgID := cuerpo["organizacion"].(map[string]any)["id"].(string)
	t.Cleanup(func() {
		for _, sql := range []string{
			`DELETE FROM sesiones WHERE org_id = $1`, `DELETE FROM usuarios WHERE org_id = $1`,
			`DELETE FROM sedes WHERE org_id = $1`, `DELETE FROM organizaciones WHERE id = $1`,
		} {
			s.pool.Exec(context.Background(), sql, orgID)
		}
	})

	t.Run("correo con mayúsculas y espacios entra igual", func(t *testing.T) {
		estado, cuerpo := s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{
			"correo": "  " + bytesUpper(correo) + " ", "contrasena": contrasena,
		})
		esperar(t, estado, http.StatusOK, cuerpo)
	})

	t.Run("correo inexistente y contraseña mala dan el mismo error", func(t *testing.T) {
		e1, c1 := s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{"correo": correoNuevo(), "contrasena": contrasena})
		e2, c2 := s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{"correo": correo, "contrasena": "otra-clave-mala"})
		esperar(t, e1, http.StatusUnauthorized, c1)
		esperar(t, e2, http.StatusUnauthorized, c2)
		if c1["mensaje"] != c2["mensaje"] || c1["codigo"] != c2["codigo"] {
			t.Fatalf("los mensajes revelan si el correo existe: %v vs %v", c1, c2)
		}
	})

	t.Run("correo repetido en el registro", func(t *testing.T) {
		estado, cuerpo := s.nuevoCliente(t).pedir("POST", "/auth/registro", map[string]any{
			"empresa": "Otra", "nombre": "X", "correo": correo, "contrasena": contrasena,
		})
		esperar(t, estado, http.StatusConflict, cuerpo)
		var n int
		s.pool.QueryRow(context.Background(), `SELECT count(*) FROM organizaciones WHERE nombre = 'Otra' AND NOT EXISTS (SELECT 1 FROM usuarios u WHERE u.org_id = organizaciones.id)`).Scan(&n)
		if n != 0 {
			t.Fatal("la transacción no se deshizo: quedó una organización sin usuarios")
		}
	})

	t.Run("bloqueo tras 5 intentos fallidos", func(t *testing.T) {
		// Ya hubo 1 fallo arriba (contraseña mala). 4 más llegan a 5.
		for i := 0; i < 4; i++ {
			estado, cuerpo := s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{"correo": correo, "contrasena": "mala-mala-mala"})
			esperar(t, estado, http.StatusUnauthorized, cuerpo)
		}
		// Ahora ni con la contraseña buena.
		estado, cuerpo := s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{"correo": correo, "contrasena": contrasena})
		esperar(t, estado, http.StatusTooManyRequests, cuerpo)
	})
}

func bytesUpper(s string) string { return string(bytes.ToUpper([]byte(s))) }

func TestRutasProtegidas(t *testing.T) {
	s := nuevoServidor(t)
	_, orgID, _ := s.empresa(t, "Taller Prueba")
	anonimo := s.nuevoCliente(t)

	t.Run("sin sesión da 401", func(t *testing.T) {
		for _, ruta := range []string{"/me", "/productos", "/usuarios", "/ruta-que-no-existe"} {
			estado, cuerpo := anonimo.pedir("GET", ruta, nil)
			esperar(t, estado, http.StatusUnauthorized, cuerpo)
		}
	})

	t.Run("X-Org-ID no sirve con el modo dev apagado", func(t *testing.T) {
		estado, cuerpo := anonimo.pedir("GET", "/productos", nil, "X-Org-ID", orgID)
		esperar(t, estado, http.StatusUnauthorized, cuerpo)
	})

	t.Run("cookie inventada da 401", func(t *testing.T) {
		req, _ := http.NewRequest("GET", s.srv.URL+"/me", nil)
		req.AddCookie(&http.Cookie{Name: "trazo_sesion", Value: "token-inventado"})
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		esperar(t, res.StatusCode, http.StatusUnauthorized, nil)
	})

	t.Run("logout es público", func(t *testing.T) {
		estado, cuerpo := anonimo.pedir("POST", "/auth/logout", nil)
		esperar(t, estado, http.StatusNoContent, cuerpo)
	})
}

func TestGestionDeUsuarios(t *testing.T) {
	s := nuevoServidor(t)
	adminA, orgA, sedeA := s.empresa(t, "Empresa A")
	adminB, _, sedeB := s.empresa(t, "Empresa B")
	correoOperario := correoNuevo()

	var operarioID string
	t.Run("el admin crea un operario con sede", func(t *testing.T) {
		estado, cuerpo := adminA.pedir("POST", "/usuarios", map[string]any{
			"nombre": "Operario A", "correo": correoOperario, "contrasena": contrasena,
			"rol": "operario", "sede_id": sedeA, "carnet": "C-001",
		})
		esperar(t, estado, http.StatusCreated, cuerpo)
		if _, hay := cuerpo["contrasena_hash"]; hay {
			t.Fatal("la respuesta no puede traer el hash")
		}
		operarioID = cuerpo["id"].(string)
	})

	t.Run("validaciones", func(t *testing.T) {
		casos := []struct {
			nombre string
			cuerpo map[string]any
			estado int
			codigo string
		}{
			{"operario sin sede", map[string]any{"nombre": "X", "rol": "operario", "carnet": "C-9"}, 400, "datos_invalidos"},
			{"rol inventado", map[string]any{"nombre": "X", "rol": "jefe", "correo": correoNuevo(), "contrasena": contrasena}, 400, "datos_invalidos"},
			{"admin sin correo", map[string]any{"nombre": "X", "rol": "admin", "carnet": "C-8"}, 400, "datos_invalidos"},
			{"correo sin contraseña", map[string]any{"nombre": "X", "rol": "admin", "correo": correoNuevo()}, 400, "datos_invalidos"},
			{"carnet repetido", map[string]any{"nombre": "X", "rol": "operario", "sede_id": sedeA, "carnet": "C-001"}, 409, "carnet_repetido"},
			{"correo repetido", map[string]any{"nombre": "X", "rol": "operario", "sede_id": sedeA, "correo": correoOperario, "contrasena": contrasena}, 409, "correo_en_uso"},
			// La sede existe, pero es de la empresa B: la llave foránea
			// compuesta (org_id, sede_id) lo rechaza.
			{"sede de otra empresa", map[string]any{"nombre": "X", "rol": "operario", "sede_id": sedeB, "carnet": "C-7"}, 400, "sede_no_encontrada"},
		}
		for _, c := range casos {
			t.Run(c.nombre, func(t *testing.T) {
				estado, cuerpo := adminA.pedir("POST", "/usuarios", c.cuerpo)
				esperar(t, estado, c.estado, cuerpo)
				if cuerpo["codigo"] != c.codigo {
					t.Errorf("codigo %v, esperaba %q", cuerpo["codigo"], c.codigo)
				}
			})
		}
	})

	operario := s.nuevoCliente(t)
	t.Run("el operario entra y ve su sede", func(t *testing.T) {
		estado, cuerpo := operario.pedir("POST", "/auth/login", map[string]any{"correo": correoOperario, "contrasena": contrasena})
		esperar(t, estado, http.StatusOK, cuerpo)
		if cuerpo["sede"].(map[string]any)["id"] != sedeA {
			t.Fatalf("sede inesperada: %v", cuerpo["sede"])
		}
	})

	t.Run("el operario no gestiona usuarios (403)", func(t *testing.T) {
		estado, cuerpo := operario.pedir("GET", "/usuarios", nil)
		esperar(t, estado, http.StatusForbidden, cuerpo)
	})

	t.Run("la empresa B no ve ni toca usuarios de la A", func(t *testing.T) {
		estado, cuerpo := adminB.pedir("GET", "/usuarios", nil)
		esperar(t, estado, http.StatusOK, cuerpo)
		lista := cuerpo["usuarios"].([]any)
		if len(lista) != 1 {
			t.Fatalf("B debería ver solo a su admin, ve %d usuarios", len(lista))
		}
		estado, cuerpo = adminB.pedir("POST", "/usuarios/"+operarioID+"/desactivar", nil)
		esperar(t, estado, http.StatusNotFound, cuerpo)
	})

	t.Run("la empresa B no ve productos de la A", func(t *testing.T) {
		estado, cuerpo := adminA.pedir("POST", "/productos", map[string]any{"sku": "PAP-01", "nombre": "Resma carta", "unidad": "und"})
		esperar(t, estado, http.StatusCreated, cuerpo)
		productoID := cuerpo["id"].(string)

		estado, cuerpo = adminB.pedir("GET", "/productos/"+productoID, nil)
		esperar(t, estado, http.StatusNotFound, cuerpo)
		estado, cuerpo = adminB.pedir("GET", "/productos", nil)
		esperar(t, estado, http.StatusOK, cuerpo)
		if n := len(cuerpo["productos"].([]any)); n != 0 {
			t.Fatalf("B ve %d productos de A", n)
		}
		// Ni mandando el header de la empresa A: con sesión, manda la sesión.
		estado, cuerpo = adminB.pedir("GET", "/productos/"+productoID, nil, "X-Org-ID", orgA)
		esperar(t, estado, http.StatusNotFound, cuerpo)
	})

	t.Run("el admin lista los usuarios de su empresa", func(t *testing.T) {
		estado, cuerpo := adminA.pedir("GET", "/usuarios", nil)
		esperar(t, estado, http.StatusOK, cuerpo)
		if n := len(cuerpo["usuarios"].([]any)); n != 2 {
			t.Fatalf("esperaba 2 usuarios (admin y operario), hay %d", n)
		}
	})

	t.Run("el admin no se desactiva a sí mismo", func(t *testing.T) {
		_, yo := adminA.pedir("GET", "/me", nil)
		miID := yo["usuario"].(map[string]any)["id"].(string)
		estado, cuerpo := adminA.pedir("POST", "/usuarios/"+miID+"/desactivar", nil)
		esperar(t, estado, http.StatusBadRequest, cuerpo)
	})

	t.Run("desactivar saca al operario al instante", func(t *testing.T) {
		estado, cuerpo := adminA.pedir("POST", "/usuarios/"+operarioID+"/desactivar", nil)
		esperar(t, estado, http.StatusOK, cuerpo)
		if cuerpo["activo"] != false {
			t.Fatalf("sigue activo: %v", cuerpo)
		}
		// Su sesión abierta ya no sirve...
		estado, cuerpo = operario.pedir("GET", "/me", nil)
		esperar(t, estado, http.StatusUnauthorized, cuerpo)
		// ...y no puede volver a entrar (con el mismo mensaje de siempre).
		estado, cuerpo = s.nuevoCliente(t).pedir("POST", "/auth/login", map[string]any{"correo": correoOperario, "contrasena": contrasena})
		esperar(t, estado, http.StatusUnauthorized, cuerpo)
		if cuerpo["codigo"] != "credenciales_invalidas" {
			t.Fatalf("código %v", cuerpo["codigo"])
		}
	})
}
