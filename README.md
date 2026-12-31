# Trazo

IMS (sistema de gestión de inventarios) con base de datos vectorial para solucionar la poca trazabilidad de inventarios de consumibles. Está pensado para áreas administrativas y de mantenimiento que hoy llevan su inventario en Excel o en papel, sin saber bien qué tienen, qué gastan y qué deben comprar.

La especificación completa (alcance por versiones, modelo de datos, arquitectura y decisiones) está en [docs/especificacion.md](docs/especificacion.md).

## Objetivo

- Registrar cada entrada y salida de consumibles de forma simple.
- Saber en todo momento el stock por sede y producto.
- Avisar cuando un producto baja de su stock mínimo.
- Encontrar productos aunque se escriban distinto ("guaya 2020", "gualla 2020", "ref 202089") y evitar duplicados.

## Stack

| Capa | Tecnología |
|------|------------|
| API | Go, `net/http` de la librería estándar |
| Base de datos | PostgreSQL con `pg_trgm` y `pgvector` |
| Consultas | `sqlc` (SQL a código Go tipado) |
| Frontend | React + Vite + TypeScript + TanStack Query + React Router, CSS propio |
| Entorno local | Docker Compose |

## Arquitectura

Monolito modular en un monorepo. Cada módulo de la API se divide en tres capas:

```
handler  (HTTP: lee la petición y responde JSON)
   ↓
service  (reglas de negocio)
   ↓
repo     (SQL generado con sqlc)
```

Decisiones base:

- **Los movimientos son la fuente de verdad.** El stock se actualiza en la misma transacción que registra el movimiento, así nunca quedan desalineados.
- **Multiempresa con `org_id`** en las tablas, para servir a varias organizaciones con la misma base.
- **Worker de alertas**: una goroutine con `ticker` revisa periódicamente el stock mínimo.
- **Búsqueda híbrida**: primero `pg_trgm` para errores de escritura y referencias; después embeddings con `pgvector` y un modelo local para buscar por significado.

## Estructura

```
trazo/
├── api/
│   ├── cmd/server/main.go        # arranque del servidor
│   ├── internal/
│   │   ├── productos/            # handler.go, service.go, repo.go
│   │   ├── movimientos/
│   │   ├── sedes/
│   │   ├── alertas/worker.go     # revisión de stock mínimo
│   │   ├── auth/                 # registro, login, sesiones y middleware
│   │   ├── usuarios/             # gestión de usuarios (solo admin)
│   │   └── platform/             # config, db, middleware
│   ├── db/
│   │   ├── migrations/           # SQL de esquema
│   │   └── queries/              # SQL que lee sqlc
│   └── sqlc.yaml
├── web/
│   └── src/
│       ├── lib/api.ts            # cliente HTTP (fetch + errores de la API)
│       ├── components/           # Dock, Logo, Layout, Campo, estados de carga y error
│       ├── features/             # auth, productos, movimientos, escaner
│       └── styles.css            # paleta y estilos
└── docker-compose.yml            # Postgres con pg_trgm y pgvector
```

## Cómo correrlo

```bash
# Base de datos
docker compose up -d

# Migraciones (crea las tablas). Usa goose sin instalarlo.
cd api
go run github.com/pressly/goose/v3/cmd/goose@v3.30.2 \
  -dir db/migrations postgres "postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable" up
# Para deshacerlas todas: cambiar "up" por "reset"

# API (en desarrollo, con el modo dev encendido; ver "Login y sesiones")
export DATABASE_URL="postgres://trazo:trazo@localhost:5432/trazo?sslmode=disable"
export TRAZO_MODO_DEV=true
go run ./cmd/server
# GET http://localhost:8080/health

# Tests (los de integración usan la base local)
export TRAZO_TEST_DATABASE_URL="$DATABASE_URL"
go test ./...

# Frontend (con la API corriendo en :8080)
cd ../web
npm install
npm run dev
# http://localhost:5173
```

En desarrollo, Vite reenvía `/api/*` a la API (`/api/productos` → `localhost:8080/productos`). Así el navegador ve el front y la API como un mismo sitio y la cookie de sesión funciona sin configurar CORS.

## Login y sesiones

- `POST /auth/registro` crea una empresa, su primera sede y el usuario admin, y deja la sesión iniciada.
- `POST /auth/login` y `POST /auth/logout` abren y cierran la sesión. La sesión viaja en la cookie `trazo_sesion` (HttpOnly, Secure, SameSite=Lax) y dura 7 días.
- `GET /me` devuelve el usuario, su organización y su sede.
- `GET /usuarios`, `POST /usuarios` y `POST /usuarios/{id}/desactivar` son solo para admin.
- Cualquier ruta que no sea pública pide sesión (401). Un rol sin permiso recibe 403.

Probar con curl:

```bash
curl -c cookies.txt -X POST localhost:8080/auth/registro \
  -d '{"empresa":"Papelería Demo","nombre":"Ana","correo":"ana@demo.test","contrasena":"clave-segura-123"}'
curl -b cookies.txt localhost:8080/me
```

**Modo dev** (`TRAZO_MODO_DEV=true`): acepta el header `X-Org-ID` en peticiones sin sesión, como antes del login (lo usa `scripts/probar_productos.sh`), y la cookie va sin `Secure` para funcionar con `http://localhost`. Viene apagado por defecto: nunca encenderlo en producción.

## Estado

En construcción. Listos: migraciones, productos, login multiempresa, gestión de usuarios y el frontend base (login, registro y productos). Siguen movimientos y sedes.
