// Conexión y pool a Postgres.
//
// El código de las consultas vive en el paquete sqlcdb (carpeta de al lado),
// generado por sqlc. No se edita a mano: se cambia el SQL en db/queries y se
// corre "sqlc generate".
package db

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Connect abre un pool de conexiones y comprueba que la base responda.
//
// Un pool es un grupo de conexiones abiertas que se reutilizan: cada petición
// HTTP toma una, la usa y la devuelve. Así no se abre una conexión nueva por
// cada petición (eso es lento).
func Connect(ctx context.Context, url string) (*pgxpool.Pool, error) {
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		return nil, fmt.Errorf("configurando el pool de Postgres: %w", err)
	}

	// pgxpool.New no se conecta todavía; Ping obliga a hacerlo ya para
	// enterarnos al arrancar si la base no está.
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("conectando a Postgres: %w", err)
	}
	return pool, nil
}

// TODO(movimientos): agregar aquí un helper para transacciones cuando el
// módulo de movimientos lo necesite (movimiento + existencias juntos).
