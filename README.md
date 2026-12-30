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
| Frontend | React + Vite + TanStack Query |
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
│   │   ├── auth/
│   │   └── platform/             # config, db, middleware
│   ├── db/
│   │   ├── migrations/           # SQL de esquema
│   │   └── queries/              # SQL que lee sqlc
│   └── sqlc.yaml
├── web/
│   └── src/features/             # productos, movimientos, escaner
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

# API
go run ./cmd/server
# GET http://localhost:8080/health

# Frontend
cd ../web
npm install
npm run dev
```

## Estado

Esqueleto inicial. Los módulos tienen solo su declaración de paquete y se van a implementar paso a paso.
