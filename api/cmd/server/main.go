// Entry point of the Trazo API.
// It reads the configuration, connects to Postgres, wires the modules and
// starts the HTTP server with timeouts.
package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"github.com/kev289/trazo/api/internal/alerts"
	"github.com/kev289/trazo/api/internal/auth"
	"github.com/kev289/trazo/api/internal/categories"
	"github.com/kev289/trazo/api/internal/console"
	"github.com/kev289/trazo/api/internal/counts"
	"github.com/kev289/trazo/api/internal/invitations"
	"github.com/kev289/trazo/api/internal/invoices"
	"github.com/kev289/trazo/api/internal/labels"
	"github.com/kev289/trazo/api/internal/movements"
	"github.com/kev289/trazo/api/internal/platform/clientip"
	"github.com/kev289/trazo/api/internal/platform/config"
	"github.com/kev289/trazo/api/internal/platform/db"
	"github.com/kev289/trazo/api/internal/platform/db/sqlcdb"
	"github.com/kev289/trazo/api/internal/platform/middleware"
	"github.com/kev289/trazo/api/internal/platform/ratelimit"
	"github.com/kev289/trazo/api/internal/products"
	"github.com/kev289/trazo/api/internal/purchases"
	"github.com/kev289/trazo/api/internal/realtime"
	"github.com/kev289/trazo/api/internal/sheets"
	"github.com/kev289/trazo/api/internal/sites"
	"github.com/kev289/trazo/api/internal/users"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatal(err)
	}

	// ctx is canceled with Ctrl+C (SIGINT) or when the system asks to shut down (SIGTERM).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	queries := sqlcdb.New(pool)

	// Two muxes:
	//   - mux (public): routes that need no session, such as /health and login.
	//   - protected: everything else. It is mounted on "/" wrapped in the auth
	//     middleware, so any route that is not public requires a session.
	//     A new route goes in "protected" unless it truly must be public.
	mux := http.NewServeMux()
	protected := http.NewServeMux()

	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"status":"ok"}`))
	})

	if cfg.DevMode {
		log.Println("WARNING: TRAZO_DEV_MODE=true. X-Org-ID is accepted without a session and the cookie goes without Secure. Do not use in production.")
	}

	// Each module is wired bottom-up: repo -> service -> handler.
	// main is the only one that knows the three pieces and connects them.
	authSvc := auth.NewService(auth.NewRepo(pool))
	ip := clientip.Resolver{TrustProxy: cfg.TrustProxy}
	limiter := ratelimit.New(pool)
	auth.NewHandler(authSvc, auth.Options{SecureCookie: !cfg.DevMode, IP: ip, SignupEnabled: cfg.SignupEnabled}).Register(mux, protected)
	// The platform console, for the people who run Trazo: its own session and
	// its own routes under /console, outside the companies' middleware.
	console.NewHandler(console.NewService(console.NewRepo(pool), cfg.AppURL), ip, !cfg.DevMode).Register(mux)
	// Invitations: an admin invites people by email; the link's routes are public.
	invitations.NewHandler(invitations.NewService(invitations.NewRepo(pool), authSvc, cfg.AppURL), limiter, ip, !cfg.DevMode).Register(mux, protected)
	users.NewHandler(users.NewService(users.NewRepo(pool))).Register(protected)
	products.NewHandler(products.NewService(products.NewRepo(queries))).Register(protected)
	sites.NewHandler(sites.NewService(sites.NewRepo(pool))).Register(protected)
	categories.NewHandler(categories.NewService(categories.NewRepo(pool))).Register(protected)
	// Realtime: movements publish "stock.changed" to the hub, and GET /ws
	// delivers it to the open screens of the same organization.
	hub := realtime.NewHub(realtime.DefaultBufferSize)
	movementsSvc := movements.NewService(movements.NewRepo(pool))
	movementsSvc.PublishTo(hub)
	movements.NewHandler(movementsSvc).Register(protected)
	appURL, _ := url.Parse(cfg.AppURL) // already validated by config.Load
	realtime.NewHandler(hub, realtime.Options{OriginPatterns: []string{appURL.Host}}).Register(protected)
	labels.NewHandler(labels.NewService(labels.NewRepo(queries), cfg.AppURL)).Register(protected)
	// Purchase lists: receiving one records its entries as movements, so it
	// announces the new stock on the same hub.
	purchasesSvc := purchases.NewService(purchases.NewRepo(pool))
	purchasesSvc.PublishTo(hub)
	purchases.NewHandler(purchasesSvc).Register(protected)
	// Excel and CSV import (opening stock as movements) and export.
	sheetsSvc := sheets.NewService(sheets.NewRepo(pool))
	sheetsSvc.PublishTo(hub)
	sheets.NewHandler(sheetsSvc).Register(protected)
	// Physical counts: confirming one records its differences as adjustments.
	countsSvc := counts.NewService(counts.NewRepo(pool))
	countsSvc.PublishTo(hub)
	counts.NewHandler(countsSvc).Register(protected)
	// Supplier invoices (DIAN electronic invoices): their lines become entries.
	invoicesSvc := invoices.NewService(invoices.NewRepo(pool))
	invoicesSvc.PublishTo(hub)
	invoices.NewHandler(invoicesSvc).Register(protected)

	// Minimum stock alerts: the routes, plus the worker and its listener in
	// the background (see internal/alerts). Every alert that opens, changes
	// or resolves goes to the hub as "alert.*", for the screens of its site.
	alertsRepo := alerts.NewRepo(pool)
	alerts.NewHandler(alerts.NewService(alertsRepo)).Register(protected)
	alertsWorker := alerts.NewWorker(alertsRepo, alerts.NewBroadcastNotifier(hub), alerts.Config{})
	var background sync.WaitGroup
	background.Go(func() { alertsWorker.Run(ctx) })
	background.Go(func() { alerts.NewListener(pool).Listen(ctx, alertsWorker.Signal, alertsWorker.RequestSweep) })

	// "/" catches everything that did not match a more specific public route.
	mux.Handle("/", auth.NewMiddleware(authSvc, cfg.DevMode).Require(protected))

	// Around everything, from the outside in:
	//   - the security headers on every answer;
	//   - the CSRF check: a browser on another site cannot change data;
	//   - a limit per IP of 1,200 requests a minute. A whole office can share
	//     one IP, so it is high; the logins have their own, lower limits.
	background.Go(func() { limiter.RunSweeper(ctx, 10*time.Minute) })
	apiRule := ratelimit.Rule{Bucket: "api_ip", Max: 1200, Window: time.Minute}
	handler, err := middleware.CrossOrigin([]string{cfg.AppURL}, ratelimit.PerIP(limiter, apiRule, ip.IP, mux))
	if err != nil {
		log.Fatalf("TRAZO_APP_URL: %v", err)
	}
	handler = middleware.SecurityHeaders(!cfg.DevMode, handler)

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	// Shutdown does not wait for WebSockets: closing the hub tells each open
	// screen "going away", and they reconnect to the new server.
	srv.RegisterOnShutdown(hub.Close)

	go func() {
		log.Printf("trazo api listening on :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("server error: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("shutting down server...")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Printf("error while shutting down: %v", err)
	}
	// ctx is already canceled, so the alerts worker and listener are stopping;
	// wait for them before the pool closes (defer pool.Close above).
	background.Wait()
}
