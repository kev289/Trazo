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

	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/platform/config"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/productos"
	"github.com/kev289/trazo/api/internal/usuarios"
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

	// Dos muxes:
	//   - mux (público): rutas que no piden sesión, como /health y el login.
	//   - protegido: todo lo demás. Se monta en "/" envuelto en el middleware
	//     de auth, así que cualquier ruta que no sea pública exige sesión.
	//     Una ruta nueva va en "protegido" a menos que de verdad deba ser pública.
	mux := http.NewServeMux()
	protegido := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	if cfg.ModoDev {
		log.Println("AVISO: TRAZO_MODO_DEV=true. Se acepta X-Org-ID sin sesión y la cookie va sin Secure. No usar en producción.")
	}

	// Cada módulo se arma de abajo hacia arriba: repo -> service -> handler.
	// main es el único que conoce las tres piezas y las conecta.
	authSvc := auth.NewService(auth.NewRepo(pool))
	auth.NewHandler(authSvc, !cfg.ModoDev).Registrar(mux, protegido)
	usuarios.NewHandler(usuarios.NewService(usuarios.NewRepo(pool))).Registrar(protegido)
	productos.NewHandler(productos.NewService(productos.NewRepo(queries))).Registrar(protegido)

	// TODO: registrar aquí movimientos y sedes, en el mux protegido.

	// "/" atrapa todo lo que no coincidió con una ruta pública más específica.
	mux.Handle("/", auth.NewMiddleware(authSvc, cfg.ModoDev).Requerir(protegido))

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
