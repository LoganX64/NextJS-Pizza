package httpserver

import "github.com/LoganX64/NextJS-Pizza/backend/internal/payments"

// registerPaymentsRoutes mounts the M8 payment, webhook, refund and admin
// ledger endpoints. The provider webhook is public and signature-verified;
// customer payment routes sit behind RequireAuth; admin routes require the
// admin role.
func (s *Server) registerPaymentsRoutes(h *payments.Handler) {
	v1 := s.engine.Group("/api/v1")

	webhooks := v1.Group("/payments/webhook")
	webhooks.POST("/:provider", h.Webhook)

	ordersGroup := v1.Group("/orders")
	ordersGroup.Use(s.auth.RequireAuth())
	ordersGroup.POST("/:idOrNumber/payments", h.CreateIntent)
	ordersGroup.POST("/:idOrNumber/payments/verify", h.Verify)
	ordersGroup.GET("/:idOrNumber/payments", h.ListOrderPayments)

	adminGroup := v1.Group("/admin")
	adminGroup.Use(s.auth.RequireAuth(), s.auth.RequireRole("admin"))
	adminGroup.POST("/orders/:id/refunds", h.CreateAdminRefund)
	adminGroup.PATCH("/orders/:id/payment-status", h.UpdateAdminPaymentStatus)
	adminGroup.GET("/payments", h.ListAdminPayments)
	adminGroup.GET("/refunds", h.ListAdminRefunds)
}
