// Punto de entrada de la API de Trazo.
// Lee la configuración, se conecta a Postgres, arma los módulos y levanta el
// servidor HTTP con timeouts.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/kev289/trazo/api/internal/platform/config"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/productos"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// ctx se cancela con Ctrl+C (SIGINT) o cuando el sistema pide apagar (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	queries := sqlcdb.New(pool)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	// TODO: registrar aquí las rutas de cada módulo (productos, movimientos, sedes).

	// Cada módulo se arma de abajo hacia arriba: repo -> service -> handler.
	// main es el único que conoce las tres piezas y las conecta.
	productos.NewHandler(productos.NewService(productos.NewRepo(queries))).Registrar(mux)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	go func() {
		log.Printf("trazo api escuchando en :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("error del servidor: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("apagando servidor...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("error al apagar: %v", err)
	}
}
