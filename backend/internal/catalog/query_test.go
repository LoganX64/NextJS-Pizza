package catalog

import (
	"errors"
	"net/url"
	"testing"
)

func assertValidationField(t *testing.T, err error, field string) {
	t.Helper()
	if err == nil {
		t.Fatalf("expected validation error for field %q, got nil", field)
	}
	var httpErr *HTTPError
	if !errors.As(err, &httpErr) {
		t.Fatalf("expected *HTTPError, got %T", err)
	}
	if httpErr.Status != 400 || httpErr.Code != "VALIDATION_ERROR" {
		t.Fatalf("got %d %s, want 400 VALIDATION_ERROR", httpErr.Status, httpErr.Code)
	}
	for _, detail := range httpErr.Details {
		if detail.Field == field {
			return
		}
	}
	t.Fatalf("details %v do not include field %q", httpErr.Details, field)
}

func TestParseProductListQueryDefaults(t *testing.T) {
	params, err := parseProductListQuery(url.Values{})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if params.Category != "all" || params.Sort != "popular" || !params.AvailableOnly ||
		params.Page != 1 || params.Limit != 50 || params.HasQuery {
		t.Fatalf("unexpected defaults: %+v", params)
	}
}

func TestParseProductListQueryValid(t *testing.T) {
	values := url.Values{
		"category":      {"veg"},
		"diet":          {"veg"},
		"q":             {"  paneer "},
		"sort":          {"price_asc"},
		"availableOnly": {"false"},
		"page":          {"2"},
		"limit":         {"10"},
	}
	params, err := parseProductListQuery(values)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if params.Category != "veg" || params.Diet != "veg" || !params.HasQuery || params.Query != "paneer" ||
		params.Sort != "price_asc" || params.AvailableOnly || params.Page != 2 || params.Limit != 10 {
		t.Fatalf("unexpected params: %+v", params)
	}
}

func TestParseProductListQueryValidation(t *testing.T) {
	cases := []struct {
		name  string
		query string
		field string
	}{
		{"diet all rejected", "diet=all", "diet"},
		{"diet unknown", "diet=keto", "diet"},
		{"q too short", "q=a", "q"},
		{"q empty present", "q=", "q"},
		{"q whitespace present", "q=%20%20", "q"},
		{"sort unknown", "sort=cheapest", "sort"},
		{"availableOnly invalid", "availableOnly=yes", "availableOnly"},
		{"page zero", "page=0", "page"},
		{"page not a number", "page=abc", "page"},
		{"limit zero", "limit=0", "limit"},
		{"limit too big", "limit=101", "limit"},
		{"limit not a number", "limit=many", "limit"},
	}
	for _, tc := range cases {
		values, err := url.ParseQuery(tc.query)
		if err != nil {
			t.Fatalf("%s: ParseQuery: %v", tc.name, err)
		}
		_, err = parseProductListQuery(values)
		assertValidationField(t, err, tc.field)
	}
}

func TestParsePopularDiet(t *testing.T) {
	if diet, err := parsePopularDiet(url.Values{}); err != nil || diet != "all" {
		t.Fatalf("default diet = %q, %v; want all", diet, err)
	}
	values, _ := url.ParseQuery("diet=non-veg")
	if diet, err := parsePopularDiet(values); err != nil || diet != "non-veg" {
		t.Fatalf("diet = %q, %v; want non-veg", diet, err)
	}
	values, _ = url.ParseQuery("diet=everything")
	_, err := parsePopularDiet(values)
	assertValidationField(t, err, "diet")
}

func TestParseRecommendationsQuery(t *testing.T) {
	values := url.Values{"exclude": {"margherita,pepsi", " farmhouse ", ""}}
	exclude, limit, err := parseRecommendationsQuery(values)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	want := []string{"margherita", "pepsi", "farmhouse"}
	if len(exclude) != len(want) {
		t.Fatalf("exclude = %v, want %v", exclude, want)
	}
	for i := range want {
		if exclude[i] != want[i] {
			t.Fatalf("exclude = %v, want %v", exclude, want)
		}
	}
	if limit != 6 {
		t.Fatalf("default limit = %d, want 6", limit)
	}

	values, _ = url.ParseQuery("limit=12")
	if _, limit, err = parseRecommendationsQuery(values); err != nil || limit != 12 {
		t.Fatalf("limit = %d, %v; want 12", limit, err)
	}

	for _, bad := range []string{"limit=0", "limit=13", "limit=abc"} {
		values, _ = url.ParseQuery(bad)
		_, _, err := parseRecommendationsQuery(values)
		assertValidationField(t, err, "limit")
	}
}
