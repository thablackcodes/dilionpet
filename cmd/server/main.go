package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	chimw "github.com/go-chi/chi/v5/middleware"

	"github.com/pipthablack/dilionpet/internal/config"
	"github.com/pipthablack/dilionpet/internal/db"
	"github.com/pipthablack/dilionpet/internal/handlers"
	appmw "github.com/pipthablack/dilionpet/internal/middleware"
	"github.com/pipthablack/dilionpet/internal/services"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg, err := config.Load()
	if err != nil {
		logger.Error("config", "err", err)
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := db.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		logger.Error("database", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		logger.Error("migrate", "err", err)
		os.Exit(1)
	}

	products := services.NewProductService(pool)
	puppies := services.NewPuppyService(pool)
	settings := services.NewSettingsService(pool)

	carts := services.NewCartService(pool, cfg.CartTTL)
	orders := services.NewOrderService(pool)

	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for range ticker.C {
			n, err := carts.PurgeExpired(context.Background())
			if err != nil {
				logger.Error("purge carts", "err", err)
				continue
			}
			if n > 0 {
				logger.Info("purged expired carts", "count", n)
			}
		}
	}()

	sessionManager := scs.New()
	sessionManager.Lifetime = cfg.CartTTL
	sessionManager.Cookie.Name = "dilionpet_session"
	sessionManager.Cookie.HttpOnly = true
	sessionManager.Cookie.Secure = cfg.CookieSecure
	sessionManager.Cookie.SameSite = http.SameSiteLaxMode
	sessionManager.Cookie.Persist = true

	root, err := os.Getwd()
	if err != nil {
		logger.Error("cwd", "err", err)
		os.Exit(1)
	}
	tmplDir := filepath.Join(root, "web", "templates")
	tmpl, err := handlers.LoadTemplates(tmplDir)
	if err != nil {
		logger.Error("templates", "err", err)
		os.Exit(1)
	}

	uploadDir := filepath.Join(root, "web", "static", "img", "uploads")
	_ = os.MkdirAll(uploadDir, 0o755)

	h := &handlers.Handlers{
		Products:           products,
		Puppies:            puppies,
		Settings:           settings,
		Carts:              carts,
		Orders:             orders,
		Sessions:           sessionManager,
		Tmpl:               tmpl,
		TmplDir:            tmplDir,
		UploadDir:          uploadDir,
		Reload:             cfg.Env != "production",
		Logger:             logger,
		SiteURL:            cfg.SiteURL,
		GoogleVerification: cfg.GoogleVerification,
		GAMeasurementID:    cfg.GAMeasurementID,
		IndexNowKey:        cfg.IndexNowKey,
		Production:         cfg.Production,
		LookupIP:           appmw.NewLimiter(8, time.Minute),
		LookupEmail:        appmw.NewLimiter(12, time.Hour),
		CheckoutLimit:      appmw.NewLimiter(8, 10*time.Minute),
		RateLimit:          appmw.NewLimiter(30, 10*time.Minute),
		LoginLimit:         appmw.NewLimiter(8, 15*time.Minute),
		OrdersLive:         handlers.NewOrderHub(),
	}

	outer := chi.NewRouter()
	outer.Use(chimw.RequestID)
	outer.Use(chimw.RealIP)
	outer.Use(chimw.Logger)
	outer.Use(chimw.Recoverer)

	// Public assets are served before the session middleware. SCS appends
	// `Cache-Control: no-cache="Set-Cookie"` whenever it writes a session
	// cookie, which would otherwise land on every CSS, JS and product photo
	// response and blunt long-lived caching.
	staticDir := filepath.Join(root, "web", "static")
	fileServer := cacheStatic(http.FileServer(http.Dir(staticDir)))
	outer.Handle("/static/*", http.StripPrefix("/static/", fileServer))
	outer.Get("/media/products/{id}", h.ProductPhoto)
	outer.Get("/media/puppies/{id}", h.PuppyPhoto)
	outer.Get("/robots.txt", h.Robots)
	outer.Get("/sitemap.xml", h.Sitemap)

	r := chi.NewRouter()
	r.Use(appmw.Session(sessionManager))
	outer.Mount("/", r)

	r.Get("/", h.Home)
	r.Get("/shop", h.Shop)
	r.Get("/search/suggest", h.SearchSuggest)
	r.Get("/products/{id}", h.ProductDetail)
	r.Get("/puppies", h.PuppiesPage)
	r.Get("/puppies/{id}", h.PuppyDetail)
	r.Post("/products/{id}/rate", h.RateProduct)
	r.Get("/stores", h.Stores)
	r.Get("/stores/{id}", h.StoreDetail)
	r.Get("/about", h.About)
	r.Get("/tips", h.PetTips)
	r.Get("/tips/", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/tips", http.StatusPermanentRedirect)
	})
	r.Get("/reviews", h.Testimonials)
	r.Get("/stories", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/reviews", http.StatusPermanentRedirect)
	})
	r.Get("/cart", h.CartPage)
	r.Get("/checkout", h.CheckoutPage)
	r.Post("/checkout", h.PlaceOrder)
	r.Get("/orders", h.OrdersPage)
	r.Post("/orders/lookup", h.OrderLookup)
	r.Get("/order/{id}", h.OrderConfirm)
	r.Post("/order/{id}/payment", h.ReportOrderPayment)

	r.NotFound(h.NotFound)
	if cfg.IndexNowKey != "" {
		r.Get("/"+cfg.IndexNowKey+".txt", h.IndexNowKeyFile)
	}

	r.Route("/admin", func(ar chi.Router) {
		ar.Use(handlers.WithAdminConfig(cfg))
		ar.Get("/login", h.AdminLoginPage)
		ar.Post("/login", h.AdminLogin)
		ar.Group(func(pr chi.Router) {
			pr.Use(appmw.RequireAdmin(sessionManager))
			pr.Get("/", h.AdminDashboard)
			pr.Post("/logout", h.AdminLogout)
			pr.Get("/products", h.AdminProducts)
			pr.Get("/products/new", h.AdminProductNew)
			pr.Post("/products", h.AdminProductCreate)
			pr.Get("/products/{id}/edit", h.AdminProductEdit)
			pr.Post("/products/{id}", h.AdminProductUpdate)
			pr.Post("/products/{id}/delete", h.AdminProductDelete)
			pr.Get("/puppies", h.AdminPuppies)
			pr.Post("/puppies/banner", h.AdminPuppyBannerUpdate)
			pr.Get("/puppies/new", h.AdminPuppyNew)
			pr.Post("/puppies", h.AdminPuppyCreate)
			pr.Get("/puppies/{id}/edit", h.AdminPuppyEdit)
			pr.Post("/puppies/{id}", h.AdminPuppyUpdate)
			pr.Post("/puppies/{id}/delete", h.AdminPuppyDelete)
			pr.Get("/categories", h.AdminCategories)
			pr.Get("/categories/new", h.AdminCategoryNew)
			pr.Post("/categories", h.AdminCategoryCreate)
			pr.Get("/categories/{token}/edit", h.AdminCategoryEdit)
			pr.Post("/categories/{token}", h.AdminCategoryUpdate)
			pr.Post("/categories/{token}/delete", h.AdminCategoryDelete)
			pr.Get("/orders", h.AdminOrders)
			pr.Get("/orders/live", h.AdminOrderLive)
			pr.Get("/orders/{ref}", h.AdminOrderDetail)
			pr.Post("/orders/{ref}/status", h.AdminOrderStatus)
			pr.Post("/orders/{ref}/payment", h.AdminOrderPayment)
			pr.Post("/orders/{ref}/delete", h.AdminOrderDelete)
		})
	})

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           outer,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		logger.Info("DPK Petstore listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("server", "err", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
	logger.Info("shutdown complete")
}

// cacheStatic gives the unhashed CSS/JS/images a short public cache. The
// embedded ETag/Last-Modified still revalidates, so an edit shows up within
// the hour without a hard refresh.
func cacheStatic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=3600")
		next.ServeHTTP(w, r)
	})
}
