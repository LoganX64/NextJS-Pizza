package admin

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

// --- Catalog handlers (M11 #63-#80) ------------------------------------------

// ListCategories handles GET /api/v1/admin/categories.
func (h *Handler) ListCategories(c *gin.Context) {
	items, err := h.svc.ListCategories(c.Request.Context())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{"count": len(items)},
	})
}

// CreateCategory handles POST /api/v1/admin/categories.
func (h *Handler) CreateCategory(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body CategoryCreateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	category, err := h.svc.CreateCategory(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, category)
}

// UpdateCategory handles PATCH /api/v1/admin/categories/{id}.
func (h *Handler) UpdateCategory(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body CategoryUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	category, err := h.svc.UpdateCategory(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, category)
}

// DeleteCategory handles DELETE /api/v1/admin/categories/{id}.
func (h *Handler) DeleteCategory(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteCategory(c.Request.Context(), adminID, c.Param("id")); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// SetCategoryProducts handles PUT /api/v1/admin/categories/{id}/products.
func (h *Handler) SetCategoryProducts(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body CategoryProductsRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	category, err := h.svc.SetCategoryProducts(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, category)
}

// ListProducts handles GET /api/v1/admin/products.
func (h *Handler) ListProducts(c *gin.Context) {
	page, pageDetails := parsePageQuery(c)
	limit, limitDetails := parseLimitQuery(c)
	available, availableDetails := parseOptionalBoolQuery(c, "isAvailable")
	includeDeleted, includeDetails := parseOptionalBoolQuery(c, "includeDeleted")

	var details []response.Detail
	details = append(details, pageDetails...)
	details = append(details, limitDetails...)
	details = append(details, availableDetails...)
	details = append(details, includeDetails...)
	if len(details) > 0 {
		writeError(c, h.logger, validationError(details...))
		return
	}
	includeDeletedValue := false
	if includeDeleted != nil {
		includeDeletedValue = *includeDeleted
	}
	items, meta, err := h.svc.ListProducts(c.Request.Context(), AdminProductFilters{
		Q:              c.Query("q"),
		CategoryType:   c.Query("categoryType"),
		Diet:           c.Query("diet"),
		IsAvailable:    available,
		IncludeDeleted: includeDeletedValue,
		Page:           page,
		Limit:          limit,
	})
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": meta,
	})
}

// GetProduct handles GET /api/v1/admin/products/{id}.
func (h *Handler) GetProduct(c *gin.Context) {
	product, err := h.svc.GetProduct(c.Request.Context(), c.Param("id"))
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, product)
}

// CreateProduct handles POST /api/v1/admin/products.
func (h *Handler) CreateProduct(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ProductCreateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	product, err := h.svc.CreateProduct(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, product)
}

// UpdateProduct handles PATCH /api/v1/admin/products/{id}.
func (h *Handler) UpdateProduct(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ProductUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	product, err := h.svc.UpdateProduct(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, product)
}

// DeleteProduct handles DELETE /api/v1/admin/products/{id}.
func (h *Handler) DeleteProduct(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteProduct(c.Request.Context(), adminID, c.Param("id")); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// UpdateProductAvailability handles PATCH
// /api/v1/admin/products/{id}/availability.
func (h *Handler) UpdateProductAvailability(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ProductAvailabilityRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	product, err := h.svc.UpdateProductAvailability(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, product)
}

// SetProductToppings handles PUT /api/v1/admin/products/{id}/toppings.
func (h *Handler) SetProductToppings(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ProductToppingsRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	if err := h.svc.SetProductToppings(c.Request.Context(), adminID, c.Param("id"), body); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, gin.H{"message": "product toppings updated"})
}

// ListToppings handles GET /api/v1/admin/toppings.
func (h *Handler) ListToppings(c *gin.Context) {
	items, err := h.svc.ListToppings(c.Request.Context())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"data": items,
		"meta": gin.H{"count": len(items)},
	})
}

// CreateTopping handles POST /api/v1/admin/toppings.
func (h *Handler) CreateTopping(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ToppingCreateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	topping, err := h.svc.CreateTopping(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.Created(c, topping)
}

// UpdateTopping handles PATCH /api/v1/admin/toppings/{id}.
func (h *Handler) UpdateTopping(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body ToppingUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	topping, err := h.svc.UpdateTopping(c.Request.Context(), adminID, c.Param("id"), body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, topping)
}

// DeleteTopping handles DELETE /api/v1/admin/toppings/{id}.
func (h *Handler) DeleteTopping(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	if err := h.svc.DeleteTopping(c.Request.Context(), adminID, c.Param("id")); err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.NoContent(c)
}

// GetPricingOptions handles GET /api/v1/admin/pricing-options.
func (h *Handler) GetPricingOptions(c *gin.Context) {
	options, err := h.svc.GetPricingOptions(c.Request.Context())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, options)
}

// UpdatePricingOptions handles PUT /api/v1/admin/pricing-options.
func (h *Handler) UpdatePricingOptions(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body PricingOptionsUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	options, err := h.svc.UpdatePricingOptions(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, options)
}

// --- Settings handlers (M11 #89-#91) -----------------------------------------

// GetSettings handles GET /api/v1/admin/settings.
func (h *Handler) GetSettings(c *gin.Context) {
	settings, err := h.svc.GetSettings(c.Request.Context())
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, settings)
}

// UpdateSettings handles PATCH /api/v1/admin/settings.
func (h *Handler) UpdateSettings(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body SettingsUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	settings, err := h.svc.UpdateSettings(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, settings)
}

// UpdateOpeningHours handles PUT /api/v1/admin/settings/opening-hours.
func (h *Handler) UpdateOpeningHours(c *gin.Context) {
	adminID, ok := currentUserID(c)
	if !ok {
		return
	}
	var body OpeningHoursUpdateRequest
	if !decodeStrictBody(c, &body) {
		return
	}
	settings, err := h.svc.UpdateOpeningHours(c.Request.Context(), adminID, body)
	if err != nil {
		writeError(c, h.logger, err)
		return
	}
	response.OK(c, settings)
}

func parseOptionalBoolQuery(c *gin.Context, name string) (*bool, []response.Detail) {
	raw := strings.TrimSpace(c.Query(name))
	if raw == "" {
		return nil, nil
	}
	switch strings.ToLower(raw) {
	case "true":
		value := true
		return &value, nil
	case "false":
		value := false
		return &value, nil
	default:
		return nil, []response.Detail{{Field: name, Issue: "must be a boolean"}}
	}
}
