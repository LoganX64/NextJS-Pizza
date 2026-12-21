package httpserver

import (
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/contact"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/ratelimit"
)

// registerContactRoutes mounts the public contact form behind a per-IP rate
// limit and the admin contact inbox behind RequireAuth + RequireRole("admin").
func (s *Server) registerContactRoutes(h *contact.Handler) {
	v1 := s.engine.Group("/api/v1")

	contactGroup := v1.Group("/contact")
	contactGroup.Use(s.limiter.Middleware(ratelimit.Rule{
		Name:   "contact_ip",
		Limit:  s.cfg.RateLimitContactRPM,
		Window: time.Minute,
	}))
	contactGroup.POST("", h.Submit)

	adminGroup := v1.Group("/admin")
	adminGroup.Use(s.auth.RequireAuth(), s.auth.RequireRole("admin"))
	adminGroup.GET("/contact-messages", h.List)
	adminGroup.GET("/contact-messages/:id", h.Get)
	adminGroup.PATCH("/contact-messages/:id", h.Update)
	adminGroup.POST("/contact-messages/:id/reply", h.Reply)
}
