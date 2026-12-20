package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// Handler exposes the public catalog read endpoints. These routes are
// unauthenticated by design; RequireAuth must not wrap them.
type Handler struct {
	svc *Service
}

// NewHandler builds a Handler around a catalog service.
func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func marshalEnvelope(payload any) ([]byte, error) {
	return json.Marshal(payload)
}

func (h *Handler) logger() *slog.Logger {
	if h != nil && h.svc != nil && h.svc.logger != nil {
		return h.svc.logger
	}
	return slog.Default()
}

// GetSiteConfig handles GET /api/v1/site/config.
func (h *Handler) GetSiteConfig(c *gin.Context) {
	cfg, version, err := h.svc.SiteConfig(c.Request.Context())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, dataEnvelope{Data: cfg})
}

// ListCategories handles GET /api/v1/menu/categories.
func (h *Handler) ListCategories(c *gin.Context) {
	categories, version, err := h.svc.Categories(c.Request.Context())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, listEnvelope{
		Data: categories,
		Meta: countMeta{Count: len(categories)},
	})
}

// ListProducts handles GET /api/v1/menu/products.
func (h *Handler) ListProducts(c *gin.Context) {
	params, err := parseProductListQuery(c.Request.URL.Query())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	page, version, err := h.svc.Products(c.Request.Context(), params)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, listEnvelope{
		Data: page.Products,
		Meta: pageMeta{
			Page:       page.Page,
			Limit:      page.Limit,
			Total:      page.Total,
			TotalPages: page.TotalPages,
		},
	})
}

// GetProduct handles GET /api/v1/menu/products/:slug.
func (h *Handler) GetProduct(c *gin.Context) {
	detail, version, err := h.svc.ProductDetail(c.Request.Context(), c.Param("slug"))
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, dataEnvelope{Data: detail})
}

// ListPopular handles GET /api/v1/menu/popular.
func (h *Handler) ListPopular(c *gin.Context) {
	diet, err := parsePopularDiet(c.Request.URL.Query())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	items, version, err := h.svc.Popular(c.Request.Context(), diet)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, listEnvelope{
		Data: items,
		Meta: countMeta{Count: len(items)},
	})
}

// ListRecommendations handles GET /api/v1/menu/recommendations.
func (h *Handler) ListRecommendations(c *gin.Context) {
	exclude, limit, err := parseRecommendationsQuery(c.Request.URL.Query())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	products, version, err := h.svc.Recommendations(c.Request.Context(), exclude, limit)
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, listEnvelope{
		Data: products,
		Meta: countMeta{Count: len(products)},
	})
}

// ListToppings handles GET /api/v1/menu/toppings.
func (h *Handler) ListToppings(c *gin.Context) {
	toppings, version, err := h.svc.Toppings(c.Request.Context())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, listEnvelope{
		Data: toppings,
		Meta: countMeta{Count: len(toppings)},
	})
}

// ListOptions handles GET /api/v1/menu/options.
func (h *Handler) ListOptions(c *gin.Context) {
	options, version, err := h.svc.Options(c.Request.Context())
	if err != nil {
		writeError(c, h.logger(), err)
		return
	}
	h.writeCached(c, version, dataEnvelope{Data: options})
}

// writeError maps service errors to the API error envelope. Unexpected errors
// are logged by type only; raw errors and PII never reach logs.
func writeError(c *gin.Context, logger *slog.Logger, err error) {
	var httpErr *HTTPError
	if errors.As(err, &httpErr) {
		response.Error(c, httpErr.Status, httpErr.Code, httpErr.Message, httpErr.Details...)
		return
	}
	if logger == nil {
		logger = slog.Default()
	}
	logger.ErrorContext(c.Request.Context(), "catalog: unexpected error",
		"error_type", fmt.Sprintf("%T", err),
		"request_id", response.RequestID(c),
		"path", c.Request.URL.Path,
	)
	response.Error(c, http.StatusInternalServerError, response.CodeInternalError, "internal server error")
}
