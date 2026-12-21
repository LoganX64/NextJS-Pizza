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
