package admin

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/catalog"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	maxProductNameLen = 120
	maxDescriptionLen = 2000
	maxPopularTagLen  = 40
	maxToppingNameLen = 120
	maxCategoryNameLn = 120
)

var (
	slugPattern     = regexp.MustCompile(`^[a-z0-9-]+$`)
	builtinDynamic  = map[string]struct{}{"all": {}, "veg": {}, "non-veg": {}, "beverages": {}, "desserts": {}}
	productTypes    = map[string]struct{}{"pizza": {}, "beverage": {}, "side": {}, "dessert": {}}
	expectedSizes   = []string{"small", "medium", "large"}
	expectedCrusts  = []string{"thin", "thick"}
	expectedSizeSet = map[string]struct{}{"small": {}, "medium": {}, "large": {}}
	expectedCrstSet = map[string]struct{}{"thin": {}, "thick": {}}
)

type pageMeta struct {
	Page       int `json:"page"`
	Limit      int `json:"limit"`
	Total      int `json:"total"`
	TotalPages int `json:"totalPages"`
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func isBuiltinDynamicSlug(slug string) bool {
	_, ok := builtinDynamic[slug]
	return ok
}

func isValidImageURL(raw string) bool {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return false
	}
	if strings.HasPrefix(trimmed, "/") {
		if len(trimmed) < 2 || strings.HasPrefix(trimmed, "//") {
			return false
		}
		return true
	}
	parsed, err := url.Parse(trimmed)
	if err != nil {
		return false
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return false
	}
	return parsed.Host != ""
}

func validateSlugField(raw, field string, details *[]response.Detail) string {
	slug := strings.TrimSpace(raw)
	switch {
	case slug == "":
		*details = append(*details, response.Detail{Field: field, Issue: "is required"})
	case !slugPattern.MatchString(slug):
		*details = append(*details, response.Detail{Field: field, Issue: "must contain only lowercase letters, digits and hyphens"})
	}
	return slug
}

func pgErrorInfo(err error) (string, string, bool) {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		return pgErr.Code, pgErr.ConstraintName, true
	}
	return "", "", false
}

func (s *Service) bumpCatalogVersion(ctx context.Context, q *sqlc.Queries) error {
	restaurant, err := q.GetRestaurant(ctx)
	if err != nil {
		return err
	}
	_, err = q.BumpCatalogVersion(ctx, restaurant.ID)
	return err
}

// --- Categories (#63-#67) ---------------------------------------------------

// ListCategories returns every category including inactive ones with product
// counts for the admin catalog view.
func (s *Service) ListCategories(ctx context.Context) ([]AdminCategory, error) {
	rows, err := s.q.ListAdminCategories(ctx)
	if err != nil {
		return nil, s.internalError(ctx, "admin_categories_list", err)
	}
	items := make([]AdminCategory, 0, len(rows))
	for _, row := range rows {
		items = append(items, adminCategoryRowDTO(
			row.ID.String(), row.Slug, row.Name, row.ImageUrl, row.SortOrder,
			row.IsActive, row.Kind, row.ProductCount,
		))
	}
	return items, nil
}

func loadAdminCategory(ctx context.Context, q *sqlc.Queries, id uuid.UUID) (AdminCategory, error) {
	row, err := q.GetAdminCategory(ctx, id)
	if err != nil {
		return AdminCategory{}, err
	}
	return adminCategoryRowDTO(
		row.ID.String(), row.Slug, row.Name, row.ImageUrl, row.SortOrder,
		row.IsActive, row.Kind, row.ProductCount,
	), nil
}

// CreateCategory creates a curated category. New categories must be curated;
// built-in dynamic slugs are reserved (D79).
func (s *Service) CreateCategory(ctx context.Context, adminID uuid.UUID, req CategoryCreateRequest) (AdminCategory, error) {
	var details []response.Detail
	slug := validateSlugField(req.Slug, "slug", &details)
	if slug != "" && isBuiltinDynamicSlug(slug) {
		details = append(details, response.Detail{Field: "slug", Issue: "is reserved for a built-in dynamic category"})
	}
	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "name", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxCategoryNameLn:
		details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
	}
	kind := strings.TrimSpace(req.Kind)
	if kind != "curated" {
		details = append(details, response.Detail{Field: "kind", Issue: "must be curated"})
	}
	var imageURL pgtype.Text
	if req.ImageURL != nil {
		trimmed := strings.TrimSpace(*req.ImageURL)
		if !isValidImageURL(trimmed) {
			details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a rooted path or absolute http(s) URL"})
		} else {
			imageURL = pgtype.Text{String: trimmed, Valid: true}
		}
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if len(details) > 0 {
		return AdminCategory{}, validationError(details...)
	}

	id := newUUID()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_create_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	created, err := qtx.CreateCategory(ctx, sqlc.CreateCategoryParams{
		ID:        id,
		Slug:      slug,
		Name:      name,
		ImageUrl:  imageURL,
		SortOrder: int32(sortOrder),
		IsActive:  isActive,
		Kind:      kind,
	})
	if err != nil {
		if code, constraint, ok := pgErrorInfo(err); ok && code == "23505" && constraint == "categories_slug_key" {
			return AdminCategory{}, conflictError("category slug already exists")
		}
		return AdminCategory{}, s.internalError(ctx, "admin_category_create", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_create_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionCategoryCreate,
		EntityType:  "category",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": slug, "name": name, "kind": kind},
	}); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_create_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_create_commit", err)
	}
	return adminCategoryRowDTO(created.ID.String(), created.Slug, created.Name, created.ImageUrl,
		created.SortOrder, created.IsActive, created.Kind, 0), nil
}

// UpdateCategory applies a partial category update. Built-in dynamic slugs
// cannot be renamed and kind is immutable (D79).
func (s *Service) UpdateCategory(ctx context.Context, adminID uuid.UUID, idStr string, req CategoryUpdateRequest) (AdminCategory, error) {
	if !req.Slug.Set && !req.Name.Set && !req.ImageURL.Set && !req.SortOrder.Set && !req.IsActive.Set {
		return AdminCategory{}, validationError(response.Detail{Field: "body", Issue: "at least one field is required"})
	}
	var details []response.Detail
	var newSlug string
	if req.Slug.Set {
		switch {
		case req.Slug.Null:
			details = append(details, response.Detail{Field: "slug", Issue: "must be a string"})
		default:
			newSlug = validateSlugField(req.Slug.Value, "slug", &details)
		}
	}
	var newName string
	if req.Name.Set {
		if req.Name.Null {
			details = append(details, response.Detail{Field: "name", Issue: "must be a string"})
		} else {
			newName = strings.TrimSpace(req.Name.Value)
			switch {
			case newName == "":
				details = append(details, response.Detail{Field: "name", Issue: "must not be empty"})
			case utf8.RuneCountInString(newName) > maxCategoryNameLn:
				details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
			}
		}
	}
	var newImage pgtype.Text
	if req.ImageURL.Set {
		if !req.ImageURL.Null {
			trimmed := strings.TrimSpace(req.ImageURL.Value)
			if !isValidImageURL(trimmed) {
				details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a rooted path or absolute http(s) URL"})
			} else {
				newImage = pgtype.Text{String: trimmed, Valid: true}
			}
		}
	}
	if req.SortOrder.Set && req.SortOrder.Null {
		details = append(details, response.Detail{Field: "sortOrder", Issue: "must be an integer"})
	}
	if req.IsActive.Set && req.IsActive.Null {
		details = append(details, response.Detail{Field: "isActive", Issue: "must be a boolean"})
	}
	if len(details) > 0 {
		return AdminCategory{}, validationError(details...)
	}

	id, ok := parseUUIDParam(idStr)
	if !ok {
		return AdminCategory{}, categoryNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetCategoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminCategory{}, categoryNotFoundError()
		}
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_lookup", err)
	}

	slug := current.Slug
	if req.Slug.Set && newSlug != current.Slug {
		if isBuiltinDynamicSlug(current.Slug) {
			return AdminCategory{}, fieldValidationError("slug", "built-in dynamic categories cannot be renamed")
		}
		if isBuiltinDynamicSlug(newSlug) {
			return AdminCategory{}, fieldValidationError("slug", "is reserved for a built-in dynamic category")
		}
		slug = newSlug
	}
	name := current.Name
	if req.Name.Set {
		name = newName
	}
	image := current.ImageUrl
	if req.ImageURL.Set {
		image = newImage
	}
	sortOrder := current.SortOrder
	if req.SortOrder.Set {
		sortOrder = int32(req.SortOrder.Value)
	}
	isActive := current.IsActive
	if req.IsActive.Set {
		isActive = req.IsActive.Value
	}

	if _, err := qtx.UpdateCategory(ctx, sqlc.UpdateCategoryParams{
		ID:        id,
		Slug:      slug,
		Name:      name,
		ImageUrl:  image,
		SortOrder: sortOrder,
		IsActive:  isActive,
	}); err != nil {
		if code, constraint, ok := pgErrorInfo(err); ok && code == "23505" && constraint == "categories_slug_key" {
			return AdminCategory{}, conflictError("category slug already exists")
		}
		return AdminCategory{}, s.internalError(ctx, "admin_category_update", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionCategoryUpdate,
		EntityType:  "category",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": slug},
	}); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_audit", err)
	}
	updated, err := loadAdminCategory(ctx, qtx, id)
	if err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_reload", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_update_commit", err)
	}
	return updated, nil
}

// DeleteCategory soft-deactivates a category preserving memberships (D79).
func (s *Service) DeleteCategory(ctx context.Context, adminID uuid.UUID, idStr string) error {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return categoryNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "admin_category_delete_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetCategoryByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return categoryNotFoundError()
		}
		return s.internalError(ctx, "admin_category_delete_lookup", err)
	}
	if _, err := qtx.DeactivateCategory(ctx, id); err != nil {
		return s.internalError(ctx, "admin_category_delete", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return s.internalError(ctx, "admin_category_delete_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionCategoryDelete,
		EntityType:  "category",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": current.Slug},
	}); err != nil {
		return s.internalError(ctx, "admin_category_delete_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "admin_category_delete_commit", err)
	}
	return nil
}

// SetCategoryProducts replaces the ordered curated membership of a curated
// category (D80).
func (s *Service) SetCategoryProducts(ctx context.Context, adminID uuid.UUID, idStr string, req CategoryProductsRequest) (AdminCategory, error) {
	if req.ProductIDs == nil {
		return AdminCategory{}, fieldValidationError("productIds", "is required")
	}
	ids := make([]uuid.UUID, 0, len(*req.ProductIDs))
	var details []response.Detail
	seen := make(map[uuid.UUID]struct{}, len(*req.ProductIDs))
	for _, raw := range *req.ProductIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			details = append(details, response.Detail{Field: "productIds", Issue: "contains an invalid id"})
			continue
		}
		if _, dup := seen[parsed]; dup {
			details = append(details, response.Detail{Field: "productIds", Issue: "contains duplicate ids"})
			continue
		}
		seen[parsed] = struct{}{}
		ids = append(ids, parsed)
	}
	if len(details) > 0 {
		return AdminCategory{}, validationError(details...)
	}

	categoryID, ok := parseUUIDParam(idStr)
	if !ok {
		return AdminCategory{}, categoryNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	category, err := qtx.GetCategoryByID(ctx, categoryID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AdminCategory{}, categoryNotFoundError()
		}
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_lookup", err)
	}
	if category.Kind != "curated" {
		return AdminCategory{}, invalidStateError("category membership is only editable for curated categories")
	}
	for _, productID := range ids {
		if _, err := qtx.GetProductByID(ctx, productID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return AdminCategory{}, fieldValidationError("productIds", "contains an unknown or deleted product")
			}
			return AdminCategory{}, s.internalError(ctx, "admin_category_products_validate", err)
		}
	}
	if err := qtx.DeleteProductCategoriesForCategory(ctx, categoryID); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_clear", err)
	}
	for index, productID := range ids {
		if err := qtx.AddProductCategory(ctx, sqlc.AddProductCategoryParams{
			ProductID:  productID,
			CategoryID: categoryID,
			SortOrder:  int32(index),
		}); err != nil {
			return AdminCategory{}, s.internalError(ctx, "admin_category_products_add", err)
		}
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionCategoryProductsUpdate,
		EntityType:  "category",
		EntityID:    categoryID.String(),
		Metadata:    map[string]any{"productCount": len(ids)},
	}); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_audit", err)
	}
	updated, err := loadAdminCategory(ctx, qtx, categoryID)
	if err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_reload", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminCategory{}, s.internalError(ctx, "admin_category_products_commit", err)
	}
	return updated, nil
}

// --- Products (#68-#73) -----------------------------------------------------

// AdminProductFilters are the raw query filters for GET /api/v1/admin/products.
type AdminProductFilters struct {
	Q              string
	CategoryType   string
	Diet           string
	IsAvailable    *bool
	IncludeDeleted bool
	Page           int
	Limit          int
}

// ListProducts returns one filtered page of products including unavailable
// and, when requested, soft-deleted rows.
func (s *Service) ListProducts(ctx context.Context, filters AdminProductFilters) ([]catalog.Product, pageMeta, error) {
	var details []response.Detail
	q := strings.TrimSpace(filters.Q)
	if utf8.RuneCountInString(q) > maxSearchLen {
		details = append(details, response.Detail{Field: "q", Issue: "must be at most 120 characters"})
	}
	categoryType := strings.TrimSpace(filters.CategoryType)
	if categoryType != "" {
		if _, ok := productTypes[categoryType]; !ok {
			details = append(details, response.Detail{Field: "categoryType", Issue: "must be one of pizza, beverage, side, dessert"})
		}
	}
	diet := strings.TrimSpace(filters.Diet)
	if diet != "" && diet != "veg" && diet != "non-veg" {
		details = append(details, response.Detail{Field: "diet", Issue: "must be one of veg, non-veg"})
	}
	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return nil, pageMeta{}, validationError(details...)
	}

	var qArg, categoryArg, dietArg pgtype.Text
	var availableArg pgtype.Bool
	if q != "" {
		qArg = pgtype.Text{String: q, Valid: true}
	}
	if categoryType != "" {
		categoryArg = pgtype.Text{String: categoryType, Valid: true}
	}
	if diet != "" {
		dietArg = pgtype.Text{String: diet, Valid: true}
	}
	if filters.IsAvailable != nil {
		availableArg = pgtype.Bool{Bool: *filters.IsAvailable, Valid: true}
	}

	total, err := s.q.CountAdminProducts(ctx, sqlc.CountAdminProductsParams{
		IncludeDeleted: filters.IncludeDeleted,
		CategoryType:   categoryArg,
		Diet:           dietArg,
		IsAvailable:    availableArg,
		Q:              qArg,
	})
	if err != nil {
		return nil, pageMeta{}, s.internalError(ctx, "admin_products_count", err)
	}

	rows, err := s.q.ListAdminProducts(ctx, sqlc.ListAdminProductsParams{
		IncludeDeleted: filters.IncludeDeleted,
		CategoryType:   categoryArg,
		Diet:           dietArg,
		IsAvailable:    availableArg,
		Q:              qArg,
		Limit:          int32(filters.Limit),
		Offset:         pageOffset(filters.Page, filters.Limit),
	})
	if err != nil {
		return nil, pageMeta{}, s.internalError(ctx, "admin_products_list", err)
	}
	items := make([]catalog.Product, 0, len(rows))
	for _, row := range rows {
		items = append(items, productDTO(row))
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(filters.Limit) - 1) / int64(filters.Limit))
	}
	return items, pageMeta{
		Page:       filters.Page,
		Limit:      filters.Limit,
		Total:      int(total),
		TotalPages: totalPages,
	}, nil
}

// GetProduct returns one product by ID even when soft-deleted.
func (s *Service) GetProduct(ctx context.Context, idStr string) (catalog.Product, error) {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return catalog.Product{}, productNotFoundError()
	}
	row, err := s.q.GetAdminProductByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Product{}, productNotFoundError()
		}
		return catalog.Product{}, s.internalError(ctx, "admin_product_lookup", err)
	}
	return productDTO(row), nil
}

type productCandidate struct {
	Slug               string
	Name               string
	Description        string
	ImageURL           string
	CategoryType       string
	BasePricePaise     int64
	IsVeg              *bool
	Shape              *string
	IsAvailable        bool
	IsPopular          bool
	PopularRank        *int
	PopularTag         *string
	IsRecommended      bool
	RecommendationRank *int
	SortOrder          int
}

type normalizedProduct struct {
	Slug               string
	Name               string
	Description        string
	ImageURL           string
	CategoryType       string
	BasePricePaise     int64
	IsVeg              pgtype.Bool
	Shape              pgtype.Text
	IsAvailable        bool
	IsPopular          bool
	PopularRank        pgtype.Int4
	PopularTag         pgtype.Text
	IsRecommended      bool
	RecommendationRank pgtype.Int4
	SortOrder          int32
}

func productCandidateFromRow(row sqlc.Product) productCandidate {
	return productCandidate{
		Slug:               row.Slug,
		Name:               row.Name,
		Description:        row.Description,
		ImageURL:           row.ImageUrl,
		CategoryType:       row.CategoryType,
		BasePricePaise:     row.BasePricePaise,
		IsVeg:              boolPointer(row.IsVeg),
		Shape:              textPointer(row.Shape),
		IsAvailable:        row.IsAvailable,
		IsPopular:          row.IsPopular,
		PopularRank:        int4Pointer(row.PopularRank),
		PopularTag:         textPointer(row.PopularTag),
		IsRecommended:      row.IsRecommended,
		RecommendationRank: int4Pointer(row.RecommendationRank),
		SortOrder:          int(row.SortOrder),
	}
}

func normalizeProduct(c productCandidate) (normalizedProduct, []response.Detail) {
	var details []response.Detail

	slug := strings.TrimSpace(c.Slug)
	switch {
	case slug == "":
		details = append(details, response.Detail{Field: "slug", Issue: "is required"})
	case !slugPattern.MatchString(slug):
		details = append(details, response.Detail{Field: "slug", Issue: "must contain only lowercase letters, digits and hyphens"})
	}

	name := strings.TrimSpace(c.Name)
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "name", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxProductNameLen:
		details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
	}

	if utf8.RuneCountInString(c.Description) > maxDescriptionLen {
		details = append(details, response.Detail{Field: "description", Issue: "must be at most 2000 characters"})
	}

	imageURL := strings.TrimSpace(c.ImageURL)
	if !isValidImageURL(imageURL) {
		details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a non-empty rooted path or absolute http(s) URL"})
	}

	categoryType := strings.TrimSpace(c.CategoryType)
	categoryTypeKnown := false
	switch {
	case categoryType == "":
		details = append(details, response.Detail{Field: "categoryType", Issue: "is required"})
	default:
		if _, ok := productTypes[categoryType]; !ok {
			details = append(details, response.Detail{Field: "categoryType", Issue: "must be one of pizza, beverage, side, dessert"})
		} else {
			categoryTypeKnown = true
		}
	}

	if c.BasePricePaise < 0 {
		details = append(details, response.Detail{Field: "basePricePaise", Issue: "must be at least 0"})
	}

	shape := c.Shape
	if categoryTypeKnown {
		if categoryType == "pizza" {
			if c.IsVeg == nil {
				details = append(details, response.Detail{Field: "isVeg", Issue: "is required for pizzas"})
			}
			if shape == nil {
				defaultShape := "round"
				shape = &defaultShape
			} else if *shape != "round" && *shape != "square" {
				details = append(details, response.Detail{Field: "shape", Issue: "must be one of round, square"})
			}
		} else if shape != nil {
			details = append(details, response.Detail{Field: "shape", Issue: "must be null for non-pizza products"})
		}
	}

	if c.IsPopular {
		switch {
		case c.PopularRank == nil:
			details = append(details, response.Detail{Field: "popularRank", Issue: "is required when isPopular is true"})
		case *c.PopularRank < 1:
			details = append(details, response.Detail{Field: "popularRank", Issue: "must be at least 1"})
		}
	} else if c.PopularRank != nil {
		details = append(details, response.Detail{Field: "popularRank", Issue: "must be null when isPopular is false"})
	}

	var popularTag pgtype.Text
	if c.PopularTag != nil {
		trimmed := strings.TrimSpace(*c.PopularTag)
		if trimmed != "" {
			if utf8.RuneCountInString(trimmed) > maxPopularTagLen {
				details = append(details, response.Detail{Field: "popularTag", Issue: "must be at most 40 characters"})
			} else {
				popularTag = pgtype.Text{String: trimmed, Valid: true}
			}
		}
	}

	if c.IsRecommended {
		switch {
		case c.RecommendationRank == nil:
			details = append(details, response.Detail{Field: "recommendationRank", Issue: "is required when isRecommended is true"})
		case *c.RecommendationRank < 1:
			details = append(details, response.Detail{Field: "recommendationRank", Issue: "must be at least 1"})
		}
	} else if c.RecommendationRank != nil {
		details = append(details, response.Detail{Field: "recommendationRank", Issue: "must be null when isRecommended is false"})
	}

	out := normalizedProduct{
		Slug:           slug,
		Name:           name,
		Description:    c.Description,
		ImageURL:       imageURL,
		CategoryType:   categoryType,
		BasePricePaise: c.BasePricePaise,
		IsAvailable:    c.IsAvailable,
		IsPopular:      c.IsPopular,
		PopularTag:     popularTag,
		IsRecommended:  c.IsRecommended,
		SortOrder:      int32(c.SortOrder),
	}
	if c.IsVeg != nil {
		out.IsVeg = pgtype.Bool{Bool: *c.IsVeg, Valid: true}
	}
	if shape != nil {
		out.Shape = pgtype.Text{String: *shape, Valid: true}
	}
	if c.PopularRank != nil {
		out.PopularRank = pgtype.Int4{Int32: int32(*c.PopularRank), Valid: true}
	}
	if c.RecommendationRank != nil {
		out.RecommendationRank = pgtype.Int4{Int32: int32(*c.RecommendationRank), Valid: true}
	}
	return out, details
}

func validateCuratedCategoryIDs(ctx context.Context, q *sqlc.Queries, raw []string) ([]uuid.UUID, []response.Detail) {
	ids := make([]uuid.UUID, 0, len(raw))
	var details []response.Detail
	seen := make(map[uuid.UUID]struct{}, len(raw))
	for _, token := range raw {
		parsed, err := uuid.Parse(strings.TrimSpace(token))
		if err != nil {
			details = append(details, response.Detail{Field: "categoryIds", Issue: "contains an invalid id"})
			continue
		}
		if _, dup := seen[parsed]; dup {
			details = append(details, response.Detail{Field: "categoryIds", Issue: "contains duplicate ids"})
			continue
		}
		seen[parsed] = struct{}{}
		ids = append(ids, parsed)
	}
	if len(details) > 0 {
		return nil, details
	}
	for _, id := range ids {
		category, err := q.GetCategoryByID(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				details = append(details, response.Detail{Field: "categoryIds", Issue: "contains an unknown category"})
				continue
			}
			details = append(details, response.Detail{Field: "categoryIds", Issue: "could not be validated"})
			continue
		}
		if category.Kind != "curated" {
			details = append(details, response.Detail{Field: "categoryIds", Issue: "must reference curated categories only"})
		}
	}
	return ids, details
}

func (s *Service) replaceProductCategories(ctx context.Context, qtx *sqlc.Queries, productID uuid.UUID, categoryIDs []uuid.UUID) error {
	if err := qtx.DeleteProductCategoriesForProduct(ctx, productID); err != nil {
		return err
	}
	for index, categoryID := range categoryIDs {
		if err := qtx.AddProductCategory(ctx, sqlc.AddProductCategoryParams{
			ProductID:  productID,
			CategoryID: categoryID,
			SortOrder:  int32(index),
		}); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) mapProductWriteError(ctx context.Context, scope string, err error) error {
	code, constraint, ok := pgErrorInfo(err)
	if !ok {
		return s.internalError(ctx, scope, err)
	}
	if code == "23505" {
		switch constraint {
		case "products_slug_key":
			return conflictError("product slug already exists")
		case "idx_products_unique_popular_rank":
			return fieldValidationError("popularRank", "must be unique among popular products")
		case "idx_products_unique_recommendation_rank":
			return fieldValidationError("recommendationRank", "must be unique among recommended products")
		}
	}
	if code == "23514" || code == "23502" || code == "22P02" || code == "23503" {
		return validationError(response.Detail{Field: "body", Issue: "product data violates catalog constraints"})
	}
	return s.internalError(ctx, scope, err)
}

// CreateProduct creates a product, its curated category memberships and bumps
// catalog_version (D81).
func (s *Service) CreateProduct(ctx context.Context, adminID uuid.UUID, req ProductCreateRequest) (catalog.Product, error) {
	var details []response.Detail
	candidate := productCandidate{
		Slug:               req.Slug,
		Name:               req.Name,
		ImageURL:           req.ImageURL,
		CategoryType:       req.CategoryType,
		IsVeg:              req.IsVeg,
		Shape:              req.Shape,
		IsAvailable:        req.IsAvailable == nil || *req.IsAvailable,
		IsPopular:          req.IsPopular != nil && *req.IsPopular,
		PopularRank:        req.PopularRank,
		PopularTag:         req.PopularTag,
		IsRecommended:      req.IsRecommended != nil && *req.IsRecommended,
		RecommendationRank: req.RecommendationRank,
	}
	if req.BasePricePaise == nil {
		details = append(details, response.Detail{Field: "basePricePaise", Issue: "is required"})
	} else {
		candidate.BasePricePaise = *req.BasePricePaise
	}
	if req.Description == nil {
		details = append(details, response.Detail{Field: "description", Issue: "is required"})
	} else {
		candidate.Description = *req.Description
	}
	if req.SortOrder != nil {
		candidate.SortOrder = *req.SortOrder
	}
	normalized, productDetails := normalizeProduct(candidate)
	details = append(details, productDetails...)
	if len(details) > 0 {
		return catalog.Product{}, validationError(details...)
	}

	id := newUUID()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_create_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	categoryIDs, categoryDetails := validateCuratedCategoryIDs(ctx, qtx, req.CategoryIDs)
	if len(categoryDetails) > 0 {
		return catalog.Product{}, validationError(categoryDetails...)
	}
	row, err := qtx.CreateProduct(ctx, sqlc.CreateProductParams{
		ID:                 id,
		Slug:               normalized.Slug,
		Name:               normalized.Name,
		Description:        normalized.Description,
		ImageUrl:           normalized.ImageURL,
		CategoryType:       normalized.CategoryType,
		BasePricePaise:     normalized.BasePricePaise,
		IsVeg:              normalized.IsVeg,
		Shape:              normalized.Shape,
		IsAvailable:        normalized.IsAvailable,
		IsPopular:          normalized.IsPopular,
		PopularRank:        normalized.PopularRank,
		PopularTag:         normalized.PopularTag,
		IsRecommended:      normalized.IsRecommended,
		RecommendationRank: normalized.RecommendationRank,
		SortOrder:          normalized.SortOrder,
	})
	if err != nil {
		return catalog.Product{}, s.mapProductWriteError(ctx, "admin_product_create", err)
	}
	if err := s.replaceProductCategories(ctx, qtx, id, categoryIDs); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_create_categories", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_create_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionProductCreate,
		EntityType:  "product",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": normalized.Slug, "categoryType": normalized.CategoryType},
	}); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_create_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_create_commit", err)
	}
	return productDTO(row), nil
}

func productUpdateHasAny(req ProductUpdateRequest) bool {
	return req.Slug.Set || req.Name.Set || req.Description.Set || req.ImageURL.Set ||
		req.CategoryType.Set || req.BasePricePaise.Set || req.IsVeg.Set || req.Shape.Set ||
		req.IsAvailable.Set || req.IsPopular.Set || req.PopularRank.Set || req.PopularTag.Set ||
		req.IsRecommended.Set || req.RecommendationRank.Set || req.SortOrder.Set || req.CategoryIDs.Set
}

// UpdateProduct applies a partial product update and re-validates the
// resulting product (D81).
func (s *Service) UpdateProduct(ctx context.Context, adminID uuid.UUID, idStr string, req ProductUpdateRequest) (catalog.Product, error) {
	if !productUpdateHasAny(req) {
		return catalog.Product{}, validationError(response.Detail{Field: "body", Issue: "at least one field is required"})
	}
	var details []response.Detail
	if req.Slug.Set && req.Slug.Null {
		details = append(details, response.Detail{Field: "slug", Issue: "must be a string"})
	}
	if req.Name.Set && req.Name.Null {
		details = append(details, response.Detail{Field: "name", Issue: "must be a string"})
	}
	if req.Description.Set && req.Description.Null {
		details = append(details, response.Detail{Field: "description", Issue: "must be a string"})
	}
	if req.ImageURL.Set && req.ImageURL.Null {
		details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a string"})
	}
	if req.CategoryType.Set && req.CategoryType.Null {
		details = append(details, response.Detail{Field: "categoryType", Issue: "must be a string"})
	}
	if req.BasePricePaise.Set && req.BasePricePaise.Null {
		details = append(details, response.Detail{Field: "basePricePaise", Issue: "must be an integer"})
	}
	if req.IsAvailable.Set && req.IsAvailable.Null {
		details = append(details, response.Detail{Field: "isAvailable", Issue: "must be a boolean"})
	}
	if req.IsPopular.Set && req.IsPopular.Null {
		details = append(details, response.Detail{Field: "isPopular", Issue: "must be a boolean"})
	}
	if req.IsRecommended.Set && req.IsRecommended.Null {
		details = append(details, response.Detail{Field: "isRecommended", Issue: "must be a boolean"})
	}
	if req.SortOrder.Set && req.SortOrder.Null {
		details = append(details, response.Detail{Field: "sortOrder", Issue: "must be an integer"})
	}
	if req.CategoryIDs.Set && req.CategoryIDs.Null {
		details = append(details, response.Detail{Field: "categoryIds", Issue: "must be an array"})
	}
	if len(details) > 0 {
		return catalog.Product{}, validationError(details...)
	}

	id, ok := parseUUIDParam(idStr)
	if !ok {
		return catalog.Product{}, productNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetAdminProductByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Product{}, productNotFoundError()
		}
		return catalog.Product{}, s.internalError(ctx, "admin_product_update_lookup", err)
	}
	if current.DeletedAt.Valid {
		return catalog.Product{}, productNotFoundError()
	}

	candidate := productCandidateFromRow(current)
	if req.Slug.Set {
		candidate.Slug = req.Slug.Value
	}
	if req.Name.Set {
		candidate.Name = req.Name.Value
	}
	if req.Description.Set {
		candidate.Description = req.Description.Value
	}
	if req.ImageURL.Set {
		candidate.ImageURL = req.ImageURL.Value
	}
	if req.CategoryType.Set {
		candidate.CategoryType = req.CategoryType.Value
	}
	if req.BasePricePaise.Set {
		candidate.BasePricePaise = req.BasePricePaise.Value
	}
	if req.IsVeg.Set {
		if req.IsVeg.Null {
			candidate.IsVeg = nil
		} else {
			value := req.IsVeg.Value
			candidate.IsVeg = &value
		}
	}
	if req.Shape.Set {
		if req.Shape.Null {
			candidate.Shape = nil
		} else {
			value := req.Shape.Value
			candidate.Shape = &value
		}
	}
	if req.IsAvailable.Set {
		candidate.IsAvailable = req.IsAvailable.Value
	}
	if req.IsPopular.Set {
		candidate.IsPopular = req.IsPopular.Value
	}
	if req.PopularRank.Set {
		if req.PopularRank.Null {
			candidate.PopularRank = nil
		} else {
			value := req.PopularRank.Value
			candidate.PopularRank = &value
		}
	} else if req.IsPopular.Set && !req.IsPopular.Value {
		candidate.PopularRank = nil
	}
	if req.PopularTag.Set {
		if req.PopularTag.Null {
			candidate.PopularTag = nil
		} else {
			value := req.PopularTag.Value
			candidate.PopularTag = &value
		}
	}
	if req.IsRecommended.Set {
		candidate.IsRecommended = req.IsRecommended.Value
	}
	if req.RecommendationRank.Set {
		if req.RecommendationRank.Null {
			candidate.RecommendationRank = nil
		} else {
			value := req.RecommendationRank.Value
			candidate.RecommendationRank = &value
		}
	} else if req.IsRecommended.Set && !req.IsRecommended.Value {
		candidate.RecommendationRank = nil
	}
	if req.SortOrder.Set {
		candidate.SortOrder = req.SortOrder.Value
	}

	normalized, productDetails := normalizeProduct(candidate)
	if len(productDetails) > 0 {
		return catalog.Product{}, validationError(productDetails...)
	}

	var categoryIDs []uuid.UUID
	if req.CategoryIDs.Set {
		ids, categoryDetails := validateCuratedCategoryIDs(ctx, qtx, req.CategoryIDs.Value)
		if len(categoryDetails) > 0 {
			return catalog.Product{}, validationError(categoryDetails...)
		}
		categoryIDs = ids
	}

	row, err := qtx.UpdateProduct(ctx, sqlc.UpdateProductParams{
		ID:                 id,
		Slug:               normalized.Slug,
		Name:               normalized.Name,
		Description:        normalized.Description,
		ImageUrl:           normalized.ImageURL,
		CategoryType:       normalized.CategoryType,
		BasePricePaise:     normalized.BasePricePaise,
		IsVeg:              normalized.IsVeg,
		Shape:              normalized.Shape,
		IsAvailable:        normalized.IsAvailable,
		IsPopular:          normalized.IsPopular,
		PopularRank:        normalized.PopularRank,
		PopularTag:         normalized.PopularTag,
		IsRecommended:      normalized.IsRecommended,
		RecommendationRank: normalized.RecommendationRank,
		SortOrder:          normalized.SortOrder,
	})
	if err != nil {
		return catalog.Product{}, s.mapProductWriteError(ctx, "admin_product_update", err)
	}
	if req.CategoryIDs.Set {
		if err := s.replaceProductCategories(ctx, qtx, id, categoryIDs); err != nil {
			return catalog.Product{}, s.internalError(ctx, "admin_product_update_categories", err)
		}
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_update_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionProductUpdate,
		EntityType:  "product",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": normalized.Slug},
	}); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_update_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_update_commit", err)
	}
	return productDTO(row), nil
}

// DeleteProduct soft-deletes a product preserving order snapshots.
func (s *Service) DeleteProduct(ctx context.Context, adminID uuid.UUID, idStr string) error {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return productNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "admin_product_delete_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetAdminProductByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return productNotFoundError()
		}
		return s.internalError(ctx, "admin_product_delete_lookup", err)
	}
	if current.DeletedAt.Valid {
		return productNotFoundError()
	}
	if _, err := qtx.SoftDeleteProduct(ctx, id); err != nil {
		return s.internalError(ctx, "admin_product_delete", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return s.internalError(ctx, "admin_product_delete_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionProductDelete,
		EntityType:  "product",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": current.Slug},
	}); err != nil {
		return s.internalError(ctx, "admin_product_delete_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "admin_product_delete_commit", err)
	}
	return nil
}

// UpdateProductAvailability toggles a product's availability flag (#73).
func (s *Service) UpdateProductAvailability(ctx context.Context, adminID uuid.UUID, idStr string, req ProductAvailabilityRequest) (catalog.Product, error) {
	if req.IsAvailable == nil {
		return catalog.Product{}, fieldValidationError("isAvailable", "is required")
	}
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return catalog.Product{}, productNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_availability_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	row, err := qtx.SetProductAvailability(ctx, sqlc.SetProductAvailabilityParams{
		ID:          id,
		IsAvailable: *req.IsAvailable,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Product{}, productNotFoundError()
		}
		return catalog.Product{}, s.internalError(ctx, "admin_product_availability", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_availability_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionProductAvailability,
		EntityType:  "product",
		EntityID:    id.String(),
		Metadata:    map[string]any{"isAvailable": *req.IsAvailable},
	}); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_availability_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Product{}, s.internalError(ctx, "admin_product_availability_commit", err)
	}
	return productDTO(row), nil
}

// SetProductToppings replaces the topping allow-list for a pizza (#78, D82).
// An empty allow-list means all available toppings are allowed.
func (s *Service) SetProductToppings(ctx context.Context, adminID uuid.UUID, idStr string, req ProductToppingsRequest) error {
	if req.ToppingIDs == nil {
		return fieldValidationError("toppingIds", "is required")
	}
	ids := make([]uuid.UUID, 0, len(*req.ToppingIDs))
	seen := make(map[uuid.UUID]struct{}, len(*req.ToppingIDs))
	for _, raw := range *req.ToppingIDs {
		parsed, err := uuid.Parse(strings.TrimSpace(raw))
		if err != nil {
			return fieldValidationError("toppingIds", "contains an invalid id")
		}
		if _, dup := seen[parsed]; dup {
			continue
		}
		seen[parsed] = struct{}{}
		ids = append(ids, parsed)
	}

	productID, ok := parseUUIDParam(idStr)
	if !ok {
		return productNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "admin_product_toppings_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	product, err := qtx.GetAdminProductByID(ctx, productID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return productNotFoundError()
		}
		return s.internalError(ctx, "admin_product_toppings_lookup", err)
	}
	if product.DeletedAt.Valid {
		return productNotFoundError()
	}
	if product.CategoryType != "pizza" {
		return invalidStateError("toppings allow-list is only editable for pizzas")
	}
	for _, toppingID := range ids {
		if _, err := qtx.GetToppingByID(ctx, toppingID); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fieldValidationError("toppingIds", "contains an unknown topping")
			}
			return s.internalError(ctx, "admin_product_toppings_validate", err)
		}
	}
	if err := qtx.DeleteProductToppingsForProduct(ctx, productID); err != nil {
		return s.internalError(ctx, "admin_product_toppings_clear", err)
	}
	for _, toppingID := range ids {
		if err := qtx.AddProductTopping(ctx, sqlc.AddProductToppingParams{
			ProductID: productID,
			ToppingID: toppingID,
		}); err != nil {
			return s.internalError(ctx, "admin_product_toppings_add", err)
		}
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return s.internalError(ctx, "admin_product_toppings_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionProductToppingsUpdate,
		EntityType:  "product",
		EntityID:    productID.String(),
		Metadata:    map[string]any{"toppingCount": len(ids)},
	}); err != nil {
		return s.internalError(ctx, "admin_product_toppings_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "admin_product_toppings_commit", err)
	}
	return nil
}

// --- Toppings (#74-#77) -----------------------------------------------------

// ListToppings returns every topping including unavailable ones.
func (s *Service) ListToppings(ctx context.Context) ([]catalog.Topping, error) {
	rows, err := s.q.ListAllToppings(ctx)
	if err != nil {
		return nil, s.internalError(ctx, "admin_toppings_list", err)
	}
	items := make([]catalog.Topping, 0, len(rows))
	for _, row := range rows {
		items = append(items, toppingDTO(row))
	}
	return items, nil
}

// CreateTopping creates a topping (#74).
func (s *Service) CreateTopping(ctx context.Context, adminID uuid.UUID, req ToppingCreateRequest) (catalog.Topping, error) {
	var details []response.Detail
	slug := validateSlugField(req.Slug, "slug", &details)
	name := strings.TrimSpace(req.Name)
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "name", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxToppingNameLen:
		details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
	}
	var imageURL pgtype.Text
	if req.ImageURL != nil {
		trimmed := strings.TrimSpace(*req.ImageURL)
		if !isValidImageURL(trimmed) {
			details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a rooted path or absolute http(s) URL"})
		} else {
			imageURL = pgtype.Text{String: trimmed, Valid: true}
		}
	}
	var price int64
	if req.PricePaise == nil {
		details = append(details, response.Detail{Field: "pricePaise", Issue: "is required"})
	} else {
		price = *req.PricePaise
		if price < 0 {
			details = append(details, response.Detail{Field: "pricePaise", Issue: "must be at least 0"})
		}
	}
	var isVeg pgtype.Bool
	if req.IsVeg != nil {
		isVeg = pgtype.Bool{Bool: *req.IsVeg, Valid: true}
	}
	isAvailable := true
	if req.IsAvailable != nil {
		isAvailable = *req.IsAvailable
	}
	sortOrder := 0
	if req.SortOrder != nil {
		sortOrder = *req.SortOrder
	}
	if len(details) > 0 {
		return catalog.Topping{}, validationError(details...)
	}

	id := newUUID()
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_create_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	row, err := qtx.CreateTopping(ctx, sqlc.CreateToppingParams{
		ID:          id,
		Slug:        slug,
		Name:        name,
		ImageUrl:    imageURL,
		PricePaise:  price,
		IsVeg:       isVeg,
		IsAvailable: isAvailable,
		SortOrder:   int32(sortOrder),
	})
	if err != nil {
		if code, constraint, ok := pgErrorInfo(err); ok && code == "23505" && constraint == "toppings_slug_key" {
			return catalog.Topping{}, conflictError("topping slug already exists")
		}
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_create", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_create_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionToppingCreate,
		EntityType:  "topping",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": slug},
	}); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_create_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_create_commit", err)
	}
	return toppingDTO(row), nil
}

// UpdateTopping applies a partial topping update (#75).
func (s *Service) UpdateTopping(ctx context.Context, adminID uuid.UUID, idStr string, req ToppingUpdateRequest) (catalog.Topping, error) {
	if !req.Slug.Set && !req.Name.Set && !req.ImageURL.Set && !req.PricePaise.Set &&
		!req.IsVeg.Set && !req.IsAvailable.Set && !req.SortOrder.Set {
		return catalog.Topping{}, validationError(response.Detail{Field: "body", Issue: "at least one field is required"})
	}
	var details []response.Detail
	if req.Slug.Set && req.Slug.Null {
		details = append(details, response.Detail{Field: "slug", Issue: "must be a string"})
	}
	if req.Name.Set && req.Name.Null {
		details = append(details, response.Detail{Field: "name", Issue: "must be a string"})
	}
	if req.PricePaise.Set && req.PricePaise.Null {
		details = append(details, response.Detail{Field: "pricePaise", Issue: "must be an integer"})
	}
	if req.IsAvailable.Set && req.IsAvailable.Null {
		details = append(details, response.Detail{Field: "isAvailable", Issue: "must be a boolean"})
	}
	if req.SortOrder.Set && req.SortOrder.Null {
		details = append(details, response.Detail{Field: "sortOrder", Issue: "must be an integer"})
	}
	var slug string
	if req.Slug.Set && !req.Slug.Null {
		slug = validateSlugField(req.Slug.Value, "slug", &details)
	}
	var name string
	if req.Name.Set && !req.Name.Null {
		name = strings.TrimSpace(req.Name.Value)
		switch {
		case name == "":
			details = append(details, response.Detail{Field: "name", Issue: "must not be empty"})
		case utf8.RuneCountInString(name) > maxToppingNameLen:
			details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
		}
	}
	var imageURL pgtype.Text
	if req.ImageURL.Set && !req.ImageURL.Null {
		trimmed := strings.TrimSpace(req.ImageURL.Value)
		if !isValidImageURL(trimmed) {
			details = append(details, response.Detail{Field: "imageUrl", Issue: "must be a rooted path or absolute http(s) URL"})
		} else {
			imageURL = pgtype.Text{String: trimmed, Valid: true}
		}
	}
	if req.PricePaise.Set && !req.PricePaise.Null && req.PricePaise.Value < 0 {
		details = append(details, response.Detail{Field: "pricePaise", Issue: "must be at least 0"})
	}
	if len(details) > 0 {
		return catalog.Topping{}, validationError(details...)
	}

	id, ok := parseUUIDParam(idStr)
	if !ok {
		return catalog.Topping{}, toppingNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetToppingByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return catalog.Topping{}, toppingNotFoundError()
		}
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update_lookup", err)
	}
	if req.Slug.Set {
		current.Slug = slug
	}
	if req.Name.Set {
		current.Name = name
	}
	if req.ImageURL.Set {
		current.ImageUrl = imageURL
	}
	if req.PricePaise.Set {
		current.PricePaise = req.PricePaise.Value
	}
	if req.IsVeg.Set {
		if req.IsVeg.Null {
			current.IsVeg = pgtype.Bool{}
		} else {
			current.IsVeg = pgtype.Bool{Bool: req.IsVeg.Value, Valid: true}
		}
	}
	if req.IsAvailable.Set {
		current.IsAvailable = req.IsAvailable.Value
	}
	if req.SortOrder.Set {
		current.SortOrder = int32(req.SortOrder.Value)
	}

	row, err := qtx.UpdateTopping(ctx, sqlc.UpdateToppingParams{
		ID:          id,
		Slug:        current.Slug,
		Name:        current.Name,
		ImageUrl:    current.ImageUrl,
		PricePaise:  current.PricePaise,
		IsVeg:       current.IsVeg,
		IsAvailable: current.IsAvailable,
		SortOrder:   current.SortOrder,
	})
	if err != nil {
		if code, constraint, ok := pgErrorInfo(err); ok && code == "23505" && constraint == "toppings_slug_key" {
			return catalog.Topping{}, conflictError("topping slug already exists")
		}
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionToppingUpdate,
		EntityType:  "topping",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": row.Slug},
	}); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.Topping{}, s.internalError(ctx, "admin_topping_update_commit", err)
	}
	return toppingDTO(row), nil
}

// DeleteTopping soft-disables a topping, keeping the row and allow-list
// entries (D82).
func (s *Service) DeleteTopping(ctx context.Context, adminID uuid.UUID, idStr string) error {
	id, ok := parseUUIDParam(idStr)
	if !ok {
		return toppingNotFoundError()
	}
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "admin_topping_delete_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetToppingByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return toppingNotFoundError()
		}
		return s.internalError(ctx, "admin_topping_delete_lookup", err)
	}
	if _, err := qtx.DisableTopping(ctx, id); err != nil {
		return s.internalError(ctx, "admin_topping_delete", err)
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return s.internalError(ctx, "admin_topping_delete_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionToppingDelete,
		EntityType:  "topping",
		EntityID:    id.String(),
		Metadata:    map[string]any{"slug": current.Slug},
	}); err != nil {
		return s.internalError(ctx, "admin_topping_delete_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "admin_topping_delete_commit", err)
	}
	return nil
}

// --- Pricing options (#79-#80) ----------------------------------------------

func (s *Service) pricingOptions(ctx context.Context, q *sqlc.Queries) (catalog.PricingOptions, error) {
	sizeRows, err := q.ListAllSizes(ctx)
	if err != nil {
		return catalog.PricingOptions{}, err
	}
	crustRows, err := q.ListAllCrusts(ctx)
	if err != nil {
		return catalog.PricingOptions{}, err
	}
	options := catalog.PricingOptions{
		Sizes:  make([]catalog.SizeOption, 0, len(sizeRows)),
		Crusts: make([]catalog.CrustOption, 0, len(crustRows)),
	}
	for _, row := range sizeRows {
		options.Sizes = append(options.Sizes, sizeOptionDTO(row))
	}
	for _, row := range crustRows {
		options.Crusts = append(options.Crusts, crustOptionDTO(row))
	}
	return options, nil
}

// GetPricingOptions returns all five size/crust options.
func (s *Service) GetPricingOptions(ctx context.Context) (catalog.PricingOptions, error) {
	options, err := s.pricingOptions(ctx, s.q)
	if err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_get", err)
	}
	return options, nil
}

type validatedPricingOption struct {
	Slug            string
	Label           string
	PriceDeltaPaise int64
	SortOrder       int32
}

func validatePricingOptionGroup(items []PricingOptionInput, field string, expected []string, allowed map[string]struct{}, details *[]response.Detail) (map[string]validatedPricingOption, []response.Detail) {
	validated := make(map[string]validatedPricingOption, len(items))
	seen := make(map[string]struct{}, len(items))
	if len(items) != len(expected) {
		*details = append(*details, response.Detail{Field: field, Issue: "must contain " + strings.Join(expected, ", ") + " exactly once"})
	}
	for index, item := range items {
		prefix := field + "[" + itoa(index) + "]."
		slug := strings.TrimSpace(item.Slug)
		if _, ok := allowed[slug]; !ok {
			*details = append(*details, response.Detail{Field: prefix + "slug", Issue: "must be one of " + strings.Join(expected, ", ")})
		} else if _, dup := seen[slug]; dup {
			*details = append(*details, response.Detail{Field: prefix + "slug", Issue: "must be unique"})
		}
		seen[slug] = struct{}{}
		label := strings.TrimSpace(item.Label)
		if label == "" {
			*details = append(*details, response.Detail{Field: prefix + "label", Issue: "is required"})
		}
		var delta int64
		if item.PriceDeltaPaise == nil {
			*details = append(*details, response.Detail{Field: prefix + "priceDeltaPaise", Issue: "is required"})
		} else {
			delta = *item.PriceDeltaPaise
			if delta < 0 {
				*details = append(*details, response.Detail{Field: prefix + "priceDeltaPaise", Issue: "must be at least 0"})
			}
		}
		if item.IsActive != nil && !*item.IsActive {
			*details = append(*details, response.Detail{Field: prefix + "isActive", Issue: "must remain active"})
		}
		var sortOrder int
		if item.SortOrder != nil {
			sortOrder = *item.SortOrder
		}
		validated[slug] = validatedPricingOption{
			Slug:            slug,
			Label:           label,
			PriceDeltaPaise: delta,
			SortOrder:       int32(sortOrder),
		}
	}
	var missing []response.Detail
	for _, slug := range expected {
		if _, ok := seen[slug]; !ok {
			missing = append(missing, response.Detail{Field: field, Issue: "must include " + slug})
		}
	}
	return validated, missing
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	negative := n < 0
	if negative {
		n = -n
	}
	var buf [20]byte
	pos := len(buf)
	for n > 0 {
		pos--
		buf[pos] = byte('0' + n%10)
		n /= 10
	}
	if negative {
		pos--
		buf[pos] = '-'
	}
	return string(buf[pos:])
}

// UpdatePricingOptions replaces the five fixed core pricing options while
// keeping every option active (D83).
func (s *Service) UpdatePricingOptions(ctx context.Context, adminID uuid.UUID, req PricingOptionsUpdateRequest) (catalog.PricingOptions, error) {
	var details []response.Detail
	sizes, sizesMissing := validatePricingOptionGroup(req.Sizes, "sizes", expectedSizes, expectedSizeSet, &details)
	crusts, crustsMissing := validatePricingOptionGroup(req.Crusts, "crusts", expectedCrusts, expectedCrstSet, &details)
	details = append(details, sizesMissing...)
	details = append(details, crustsMissing...)
	if len(details) > 0 {
		return catalog.PricingOptions{}, validationError(details...)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	restaurant, err := qtx.GetRestaurant(ctx)
	if err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_restaurant", err)
	}
	for _, slug := range expectedSizes {
		option := sizes[slug]
		if _, err := qtx.UpdateSizeOption(ctx, sqlc.UpdateSizeOptionParams{
			Slug:            slug,
			Label:           option.Label,
			PriceDeltaPaise: option.PriceDeltaPaise,
			SortOrder:       option.SortOrder,
			IsActive:        true,
		}); err != nil {
			return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_sizes", err)
		}
	}
	for _, slug := range expectedCrusts {
		option := crusts[slug]
		if _, err := qtx.UpdateCrustOption(ctx, sqlc.UpdateCrustOptionParams{
			Slug:            slug,
			Label:           option.Label,
			PriceDeltaPaise: option.PriceDeltaPaise,
			SortOrder:       option.SortOrder,
			IsActive:        true,
		}); err != nil {
			return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_crusts", err)
		}
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_bump", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionPricingOptionsUpdate,
		EntityType:  "restaurant",
		EntityID:    restaurant.ID.String(),
		Metadata:    map[string]any{"sizes": len(expectedSizes), "crusts": len(expectedCrusts)},
	}); err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_audit", err)
	}
	options, err := s.pricingOptions(ctx, qtx)
	if err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_reload", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return catalog.PricingOptions{}, s.internalError(ctx, "admin_pricing_options_commit", err)
	}
	return options, nil
}

// --- shared mapping helpers -------------------------------------------------

func decodeStringMap(raw []byte) (map[string]string, error) {
	links := map[string]string{}
	if len(strings.TrimSpace(string(raw))) == 0 {
		return links, nil
	}
	if err := json.Unmarshal(raw, &links); err != nil {
		return nil, err
	}
	if links == nil {
		links = map[string]string{}
	}
	return links, nil
}

func mustLoadLocation(tz string) *time.Location {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil
	}
	return loc
}
