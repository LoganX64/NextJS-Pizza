package httpserver

import (
	"net/netip"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/admin"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
)

// registerAdminRoutes mounts the M10 back-office endpoints behind
// RequireAuth + RequireRole("admin").
func (s *Server) registerAdminRoutes(h *admin.Handler) {
	v1 := s.engine.Group("/api/v1")

	adminGroup := v1.Group("/admin")
	adminGroup.Use(s.auth.RequireAuth(), s.auth.RequireRole("admin"))
	adminGroup.GET("/dashboard/stats", h.DashboardStats)
	adminGroup.GET("/orders", h.ListOrders)
	adminGroup.GET("/orders/:id", h.GetOrder)
	adminGroup.PATCH("/orders/:id/status", h.UpdateOrderStatus)
	adminGroup.GET("/audit-logs", h.ListAuditLogs)
	adminGroup.GET("/users", h.ListUsers)
	adminGroup.GET("/users/:id", h.GetUser)
	adminGroup.PATCH("/users/:id", h.UpdateUser)

	// M11: admin catalog & settings (#63-#80, #89-#91).
	adminGroup.GET("/categories", h.ListCategories)
	adminGroup.POST("/categories", h.CreateCategory)
	adminGroup.PATCH("/categories/:id", h.UpdateCategory)
	adminGroup.DELETE("/categories/:id", h.DeleteCategory)
	adminGroup.PUT("/categories/:id/products", h.SetCategoryProducts)
	adminGroup.GET("/products", h.ListProducts)
	adminGroup.POST("/products", h.CreateProduct)
	adminGroup.GET("/products/:id", h.GetProduct)
	adminGroup.PATCH("/products/:id", h.UpdateProduct)
	adminGroup.DELETE("/products/:id", h.DeleteProduct)
	adminGroup.PATCH("/products/:id/availability", h.UpdateProductAvailability)
	adminGroup.PUT("/products/:id/toppings", h.SetProductToppings)
	adminGroup.GET("/toppings", h.ListToppings)
	adminGroup.POST("/toppings", h.CreateTopping)
	adminGroup.PATCH("/toppings/:id", h.UpdateTopping)
	adminGroup.DELETE("/toppings/:id", h.DeleteTopping)
	adminGroup.GET("/pricing-options", h.GetPricingOptions)
	adminGroup.PUT("/pricing-options", h.UpdatePricingOptions)
	adminGroup.GET("/settings", h.GetSettings)
	adminGroup.PATCH("/settings", h.UpdateSettings)
	adminGroup.PUT("/settings/opening-hours", h.UpdateOpeningHours)
}

// ClientIPContext stores gin's resolved client IP in the request context so
// audit writes capture it without changing service signatures.
func ClientIPContext() gin.HandlerFunc {
	return func(c *gin.Context) {
		if addr, err := netip.ParseAddr(strings.TrimSpace(c.ClientIP())); err == nil {
			c.Request = c.Request.WithContext(audit.WithClientIP(c.Request.Context(), addr))
		}
		c.Next()
	}
}
