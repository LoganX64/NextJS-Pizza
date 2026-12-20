package catalog

import (
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	defaultProductLimit   = 50
	maxProductLimit       = 100
	defaultRecommendLimit = 6
	maxRecommendations    = 12
	minSearchQueryLength  = 2
	maxSearchQueryLength  = 120
	sortPopular           = "popular"
	sortPriceAsc          = "price_asc"
	sortPriceDesc         = "price_desc"
	sortName              = "name"
	dietVeg               = "veg"
	dietNonVeg            = "non-veg"
	dietAll               = "all"
	categoryAll           = "all"
	categoryVeg           = "veg"
	categoryNonVeg        = "non-veg"
	categoryBeverages     = "beverages"
	categoryDesserts      = "desserts"
)

// ProductListParams is the validated query for GET /menu/products.
type ProductListParams struct {
	Category      string
	Diet          string
	Query         string
	HasQuery      bool
	Sort          string
	AvailableOnly bool
	Page          int
	Limit         int
}

// ProductPage is one page of products plus pagination metadata.
type ProductPage struct {
	Products   []Product
	Page       int
	Limit      int
	Total      int
	TotalPages int
}

func parseProductListQuery(values url.Values) (ProductListParams, error) {
	params := ProductListParams{
		Category:      categoryAll,
		Sort:          sortPopular,
		AvailableOnly: true,
		Page:          1,
		Limit:         defaultProductLimit,
	}
	var details []response.Detail

	if values.Has("category") {
		params.Category = values.Get("category")
	}
	if values.Has("diet") {
		switch diet := values.Get("diet"); diet {
		case dietVeg, dietNonVeg:
			params.Diet = diet
		default:
			details = append(details, response.Detail{Field: "diet", Issue: "must be one of veg or non-veg"})
		}
	}
	if values.Has("q") {
		params.HasQuery = true
		trimmed := strings.TrimSpace(values.Get("q"))
		length := utf8.RuneCountInString(trimmed)
		switch {
		case length < minSearchQueryLength:
			details = append(details, response.Detail{Field: "q", Issue: "must be at least 2 characters"})
		case length > maxSearchQueryLength:
			details = append(details, response.Detail{Field: "q", Issue: "must be at most 120 characters"})
		default:
			params.Query = trimmed
		}
	}
	if values.Has("sort") {
		switch sortKey := values.Get("sort"); sortKey {
		case sortPopular, sortPriceAsc, sortPriceDesc, sortName:
			params.Sort = sortKey
		default:
			details = append(details, response.Detail{Field: "sort", Issue: "must be one of popular, price_asc, price_desc, or name"})
		}
	}
	if values.Has("availableOnly") {
		availableOnly, err := strconv.ParseBool(values.Get("availableOnly"))
		if err != nil {
			details = append(details, response.Detail{Field: "availableOnly", Issue: "must be a boolean"})
		} else {
			params.AvailableOnly = availableOnly
		}
	}
	if values.Has("page") {
		page, err := strconv.Atoi(values.Get("page"))
		if err != nil || page < 1 {
			details = append(details, response.Detail{Field: "page", Issue: "must be an integer of at least 1"})
		} else {
			params.Page = page
		}
	}
	if values.Has("limit") {
		limit, err := strconv.Atoi(values.Get("limit"))
		if err != nil || limit < 1 || limit > maxProductLimit {
			details = append(details, response.Detail{Field: "limit", Issue: "must be an integer between 1 and 100"})
		} else {
			params.Limit = limit
		}
	}
	if len(details) > 0 {
		return ProductListParams{}, validationError(details...)
	}
	return params, nil
}

func parsePopularDiet(values url.Values) (string, error) {
	if !values.Has("diet") {
		return dietAll, nil
	}
	switch diet := values.Get("diet"); diet {
	case dietAll, dietVeg, dietNonVeg:
		return diet, nil
	default:
		return "", fieldValidationError("diet", "must be one of all, veg, or non-veg")
	}
}

func parseRecommendationsQuery(values url.Values) ([]string, int, error) {
	exclude := make([]string, 0)
	for _, raw := range values["exclude"] {
		for _, part := range strings.Split(raw, ",") {
			if trimmed := strings.TrimSpace(part); trimmed != "" {
				exclude = append(exclude, trimmed)
			}
		}
	}

	limit := defaultRecommendLimit
	if values.Has("limit") {
		parsed, err := strconv.Atoi(values.Get("limit"))
		if err != nil || parsed < 1 || parsed > maxRecommendations {
			return nil, 0, fieldValidationError("limit", "must be an integer between 1 and 12")
		}
		limit = parsed
	}
	return exclude, limit, nil
}
