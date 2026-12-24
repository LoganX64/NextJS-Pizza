// Package httpserver wires the Gin router, middleware and infrastructure
// probes for the API.
package httpserver

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/account"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/address"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/admin"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/cart"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/catalog"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/contact"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/database"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notifications"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/orders"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/payments/gateway"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/ratelimit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	readinessTimeout        = 3 * time.Second
	defaultCleanupInterval  = time.Hour
	placeholderErrorMessage = "route not found"
)

// Option customizes optional server dependencies.
type Option func(*options)

type options struct {
	notifier        notify.Notifier
	cleanupInterval time.Duration
	paymentGateway  gateway.Gateway
}

// WithNotifier overrides the email notifier used by the auth service.
func WithNotifier(n notify.Notifier) Option {
	return func(o *options) {
		o.notifier = n
	}
}

// WithPaymentGateway overrides the payment provider gateway used by the orders
// refund flow and the payments service.
func WithPaymentGateway(gw gateway.Gateway) Option {
	return func(o *options) {
		o.paymentGateway = gw
	}
}

// WithCleanupInterval overrides the housekeeping interval. Zero or negative
// values fall back to the default.
func WithCleanupInterval(d time.Duration) Option {
	return func(o *options) {
		o.cleanupInterval = d
	}
}

// Server holds the HTTP engine and shared dependencies.
type Server struct {
	cfg             *config.Config
	logger          *slog.Logger
	db              *pgxpool.Pool
	redis           *redis.Client
	engine          *gin.Engine
	v1              *gin.RouterGroup
	limiter         *ratelimit.Limiter
	auth            *auth.Service
	notifier        notify.Notifier
	dispatcher      *notify.Dispatcher
	notifications   *notifications.Service
	cleanupInterval time.Duration
	metrics         *metricsRegistry
}

type readyResponse struct {
	Status     string `json:"status"`
	DB         string `json:"db"`
	Migrations string `json:"migrations,omitempty"`
}

// New builds the router with the full middleware chain and probe routes.
func New(cfg *config.Config, logger *slog.Logger, db *pgxpool.Pool, rdb *redis.Client, opts ...Option) (*Server, error) {
	if cfg == nil {
		return nil, errors.New("httpserver: config is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	corsMiddleware, err := newCORS(cfg.CORSAllowedOrigins)
	if err != nil {
		return nil, fmt.Errorf("httpserver: cors: %w", err)
	}

	gin.SetMode(cfg.GinMode)
	engine := gin.New()
	engine.HandleMethodNotAllowed = true
	if err := engine.SetTrustedProxies(cfg.TrustedProxies); err != nil {
		return nil, fmt.Errorf("httpserver: trusted proxies: %w", err)
	}

	chain := []gin.HandlerFunc{
		RequestID(),
		ClientIPContext(),
		AccessLog(logger),
		Recovery(logger),
		SecurityHeaders(cfg.AppEnv == config.EnvProduction),
		corsMiddleware,
		BodyLimit(cfg.HTTPMaxBodyBytes),
		Timeout(cfg.HTTPWriteTimeout),
	}
	var metrics *metricsRegistry
	if cfg.MetricsEnabled {
		metrics = newMetricsRegistry()
	}
	s := &Server{
		cfg:     cfg,
		logger:  logger,
		db:      db,
		redis:   rdb,
		engine:  engine,
		metrics: metrics,
	}
	if metrics != nil {
		chain = append(chain, s.metricsMiddleware())
	}
	engine.Use(chain...)

	limiter := ratelimit.New(rdb, logger, cfg.RateLimitEnabled)

	settings := options{cleanupInterval: defaultCleanupInterval}
	for _, opt := range opts {
		if opt != nil {
			opt(&settings)
		}
	}
	if settings.cleanupInterval <= 0 {
		settings.cleanupInterval = defaultCleanupInterval
	}
	if settings.notifier == nil {
		settings.notifier = notify.FromConfig(cfg, logger)
	}
	dispatcher := notify.NewDispatcher(settings.notifier, logger, 0)
	cleanupDispatcher := true
	defer func() {
		if cleanupDispatcher {
			dispatcher.Close()
		}
	}()

	authSvc, err := auth.NewService(cfg, logger, db, limiter, dispatcher)
	if err != nil {
		return nil, fmt.Errorf("httpserver: auth: %w", err)
	}

	v1 := engine.Group("/api/v1")
	v1.Use(limiter.Middleware(ratelimit.Rule{
		Name:   "api_ip",
		Limit:  cfg.RateLimitRPM,
		Window: time.Minute,
	}))

	s.v1 = v1
	s.limiter = limiter
	s.auth = authSvc
	s.notifier = dispatcher
	s.dispatcher = dispatcher
	s.cleanupInterval = settings.cleanupInterval

	engine.GET("/healthz", s.handleHealthz)
	engine.GET("/readyz", s.handleReadyz)
	if cfg.AppEnv != config.EnvProduction {
		s.registerDocsRoutes()
	}
	if cfg.MetricsEnabled {
		s.registerMetricsRoute()
	}

	s.registerAuthRoutes()
	s.registerProtectedPlaceholders()

	if db != nil {
		accountSvc, err := account.NewService(cfg, logger, db)
		if err != nil {
			return nil, fmt.Errorf("httpserver: account: %w", err)
		}
		addressSvc, err := address.NewService(cfg, logger, db)
		if err != nil {
			return nil, fmt.Errorf("httpserver: address: %w", err)
		}
		s.registerCustomerRoutes(account.NewHandler(accountSvc), address.NewHandler(addressSvc))

		catalogSvc, err := catalog.NewService(cfg, logger, db)
		if err != nil {
			return nil, fmt.Errorf("httpserver: catalog: %w", err)
		}
		s.registerCatalogRoutes(catalog.NewHandler(catalogSvc))

		pricingSvc, err := pricing.NewService(cfg, logger, db)
		if err != nil {
			return nil, fmt.Errorf("httpserver: pricing: %w", err)
		}
		s.registerPricingRoutes(pricing.NewHandler(pricingSvc))

		cartSvc, err := cart.NewService(cfg, logger, db)
		if err != nil {
			return nil, fmt.Errorf("httpserver: cart: %w", err)
		}
		s.registerCartRoutes(cart.NewHandler(cartSvc))

		orderOpts := make([]orders.Option, 0, 1)
		paymentOpts := make([]payments.Option, 0, 2)
		if settings.paymentGateway != nil {
			orderOpts = append(orderOpts, orders.WithGateway(settings.paymentGateway))
			paymentOpts = append(paymentOpts, payments.WithGateway(settings.paymentGateway))
		}
		notificationSvc := notifications.NewService(db, logger, dispatcher.Inner(), dispatcher)
		s.notifications = notificationSvc
		orderOpts = append(orderOpts, orders.WithEventSink(notificationSvc))
		paymentOpts = append(paymentOpts, payments.WithEventSink(notificationSvc), payments.WithRefundNotifier(notificationSvc))

		ordersSvc, err := orders.NewService(cfg, logger, db, cartSvc, orderOpts...)
		if err != nil {
			return nil, fmt.Errorf("httpserver: orders: %w", err)
		}
		s.registerOrdersRoutes(orders.NewHandler(ordersSvc))

		paymentsSvc, err := payments.NewService(cfg, logger, db, paymentOpts...)
		if err != nil {
			return nil, fmt.Errorf("httpserver: payments: %w", err)
		}
		s.registerPaymentsRoutes(payments.NewHandler(paymentsSvc))

		contactSvc, err := contact.NewService(logger, db, dispatcher)
		if err != nil {
			return nil, fmt.Errorf("httpserver: contact: %w", err)
		}
		s.registerContactRoutes(contact.NewHandler(contactSvc))

		adminOpts := make([]admin.Option, 0, 2)
		if settings.paymentGateway != nil {
			adminOpts = append(adminOpts, admin.WithGateway(settings.paymentGateway))
		}
		adminOpts = append(adminOpts, admin.WithEventSink(notificationSvc))
		adminSvc, err := admin.NewService(cfg, logger, db, adminOpts...)
		if err != nil {
			return nil, fmt.Errorf("httpserver: admin: %w", err)
		}
		s.registerAdminRoutes(admin.NewHandler(adminSvc))
	}

	engine.NoRoute(func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, "route not found")
	})
	engine.NoMethod(func(c *gin.Context) {
		response.Error(c, http.StatusMethodNotAllowed, response.CodeMethodNotAllowed, "method not allowed")
	})

	cleanupDispatcher = false
	return s, nil
}

func (s *Server) registerAuthRoutes() {
	v1 := s.v1
	ag := v1.Group("/auth")
	h := auth.NewHandler(s.auth)

	ag.POST("/register", h.Register)
	ag.POST("/login", h.Login)
	ag.POST("/refresh", h.Refresh)
	ag.POST("/forgot-password", h.ForgotPassword)
	ag.POST("/reset-password", h.ResetPassword)
	ag.POST("/verify-email", h.VerifyEmail)
	ag.POST("/resend-verification", h.ResendVerification)

	protectedAuth := ag.Group("")
	protectedAuth.Use(s.auth.RequireAuth())
	protectedAuth.POST("/logout", h.Logout)
	protectedAuth.GET("/me", h.Me)
	protectedAuth.POST("/change-password", h.ChangePassword)
	protectedAuth.GET("/sessions", h.ListSessions)
	protectedAuth.DELETE("/sessions/:sessionId", h.RevokeSession)
}

// registerCustomerRoutes mounts the account and address book endpoints
// behind RequireAuth. Preset avatar uploads and email changes do not exist.
func (s *Server) registerCustomerRoutes(accountHandler *account.Handler, addressHandler *address.Handler) {
	v1 := s.v1

	users := v1.Group("/users/me")
	users.Use(s.auth.RequireAuth())
	users.GET("", accountHandler.GetMe)
	users.PATCH("", accountHandler.UpdateMe)
	users.DELETE("", accountHandler.DeleteMe)
	users.PATCH("/preferences", accountHandler.UpdatePreferences)

	addresses := v1.Group("/addresses")
	addresses.Use(s.auth.RequireAuth())
	addresses.GET("", addressHandler.List)
	addresses.POST("", addressHandler.Create)
	addresses.GET("/:id", addressHandler.Get)
	addresses.PATCH("/:id", addressHandler.Update)
	addresses.DELETE("/:id", addressHandler.Delete)
	addresses.PUT("/:id/default", addressHandler.SetDefault)
}

// registerCatalogRoutes mounts the public catalog read endpoints. They
// are intentionally unauthenticated and carry ETag/cache headers (D46).
func (s *Server) registerCatalogRoutes(h *catalog.Handler) {
	v1 := s.v1

	site := v1.Group("/site")
	site.GET("/config", h.GetSiteConfig)

	menu := v1.Group("/menu")
	menu.GET("/categories", h.ListCategories)
	menu.GET("/products", h.ListProducts)
	menu.GET("/products/:slug", h.GetProduct)
	menu.GET("/popular", h.ListPopular)
	menu.GET("/recommendations", h.ListRecommendations)
	menu.GET("/toppings", h.ListToppings)
	menu.GET("/options", h.ListOptions)
}

// registerPricingRoutes mounts the public pricing endpoints. The quote
// endpoint is intentionally unauthenticated: browsing and cart previews happen
// before sign-in and prices are always recomputed server-side.
func (s *Server) registerPricingRoutes(h *pricing.Handler) {
	v1 := s.v1

	pricingGroup := v1.Group("/pricing")
	pricingGroup.POST("/quote", h.Quote)
}

// registerCartRoutes mounts the authenticated cart endpoints behind RequireAuth
// and a per-user Redis rate limit.
func (s *Server) registerCartRoutes(h *cart.Handler) {
	v1 := s.v1

	cartGroup := v1.Group("/cart")
	cartGroup.Use(
		s.auth.RequireAuth(),
		s.limiter.Middleware(ratelimit.Rule{
			Name:   "cart_user",
			Limit:  s.cfg.RateLimitCartUserRPM,
			Window: time.Minute,
			KeyFunc: func(c *gin.Context) string {
				if userID, ok := auth.CurrentUserID(c); ok {
					return "user:" + userID.String()
				}
				return "ip:" + c.ClientIP()
			},
		}),
	)
	cartGroup.GET("", h.Get)
	cartGroup.DELETE("", h.Clear)
	cartGroup.POST("/items", h.AddItem)
	cartGroup.PATCH("/items/:itemId", h.UpdateItem)
	cartGroup.DELETE("/items/:itemId", h.RemoveItem)
}

// registerOrdersRoutes mounts the authenticated order lifecycle endpoints
// behind RequireAuth.
func (s *Server) registerOrdersRoutes(h *orders.Handler) {
	v1 := s.v1

	ordersGroup := v1.Group("/orders")
	ordersGroup.Use(s.auth.RequireAuth())
	ordersGroup.GET("", h.List)
	ordersGroup.POST("", h.Checkout)
	ordersGroup.GET("/active", h.Active)
	ordersGroup.GET("/:idOrNumber", h.Get)
	ordersGroup.GET("/:idOrNumber/tracking", h.Tracking)
	ordersGroup.POST("/:idOrNumber/cancel", h.Cancel)
	ordersGroup.POST("/:idOrNumber/reorder", h.Reorder)
}

// registerProtectedPlaceholders reserves future private route bases behind
// RequireAuth so anonymous access is impossible by construction.
func (s *Server) registerProtectedPlaceholders() {
	protected := s.v1.Group("")
	protected.Use(s.auth.RequireAuth())

	placeholder := func(c *gin.Context) {
		response.Error(c, http.StatusNotFound, response.CodeNotFound, placeholderErrorMessage)
	}
	// Cart methods without a real handler stay protected placeholders so they
	// still require authentication instead of falling through to NoRoute.
	protected.POST("/cart", placeholder)
	protected.PATCH("/cart", placeholder)
	protected.GET("/cart/items", placeholder)
}

// Handler returns the HTTP handler for the server.
func (s *Server) Handler() http.Handler {
	return s.engine
}

// Engine exposes the underlying Gin engine for route registration.
func (s *Server) Engine() *gin.Engine {
	return s.engine
}

// Limiter exposes the shared rate limiter for route-level middleware.
func (s *Server) Limiter() *ratelimit.Limiter {
	return s.limiter
}

// Auth exposes the auth service for housekeeping and tests.
func (s *Server) Auth() *auth.Service {
	return s.auth
}

// Notifier exposes the async notification dispatcher.
func (s *Server) Notifier() notify.Notifier {
	if s == nil {
		return nil
	}
	return s.notifier
}

// Notifications exposes the event-driven notification service when a database
// is configured.
func (s *Server) Notifications() *notifications.Service {
	if s == nil {
		return nil
	}
	return s.notifications
}

// Close drains the notification worker and releases background resources. It is
// safe to call multiple times.
func (s *Server) Close() {
	if s == nil {
		return
	}
	if s.dispatcher != nil {
		s.dispatcher.Close()
	}
}

// StartHousekeeping launches the auth housekeeping loop. It runs an immediate
// cleanup pass and then repeats on the configured interval until ctx is done.
func (s *Server) StartHousekeeping(ctx context.Context) {
	if s.auth == nil {
		return
	}
	go auth.NewHousekeeper(s.auth, s.cleanupInterval, s.logger).Run(ctx)
}

func (s *Server) handleHealthz(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok"})
}

func (s *Server) handleReadyz(c *gin.Context) {
	ctx, cancel := context.WithTimeout(c.Request.Context(), readinessTimeout)
	defer cancel()

	state := database.CheckReady(ctx, s.db)
	body := readyResponse{
		Status:     "not_ready",
		DB:         "down",
		Migrations: string(state.Migrations),
	}
	status := http.StatusServiceUnavailable
	if state.DBUp {
		body.DB = "up"
		if state.Migrations == database.MigrationsUpToDate {
			body.Status = "ready"
			status = http.StatusOK
		}
	}
	c.JSON(status, body)
}
