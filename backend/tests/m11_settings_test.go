package tests

import (
	"net/http"
	"testing"
	"time"
)

// --- Seeded settings assertions ---------------------------------------------

func m11AssertSeedOpeningHours(t *testing.T, label string, hours []m5OpeningHour) {
	t.Helper()
	want := []struct {
		day    int
		label  string
		opens  string
		closes string
	}{
		{0, "Sunday", "12:00", "22:00"},
		{1, "Monday", "11:00", "23:00"},
		{2, "Tuesday", "11:00", "23:00"},
		{3, "Wednesday", "11:00", "23:00"},
		{4, "Thursday", "11:00", "23:00"},
		{5, "Friday", "11:00", "00:00"},
		{6, "Saturday", "11:00", "00:00"},
	}
	if len(hours) != len(want) {
		t.Fatalf("%s: openingHours len = %d, want %d", label, len(hours), len(want))
	}
	for i, w := range want {
		got := hours[i]
		if got.DayOfWeek != w.day || got.DayLabel != w.label || got.IsClosed {
			t.Errorf("%s: openingHours[%d] = day %d label %q closed %t, want day %d label %q open",
				label, i, got.DayOfWeek, got.DayLabel, got.IsClosed, w.day, w.label)
		}
		if got.OpensAt == nil || *got.OpensAt != w.opens || got.ClosesAt == nil || *got.ClosesAt != w.closes {
			t.Errorf("%s: openingHours[%d] times = %v-%v, want %s-%s",
				label, i, got.OpensAt, got.ClosesAt, w.opens, w.closes)
		}
	}
}

func m11AssertSeedSettings(t *testing.T, label string, s m11Settings) {
	t.Helper()
	if s.Name != "Pizzaiolo" {
		t.Errorf("%s: name = %q, want Pizzaiolo", label, s.Name)
	}
	if s.Tagline != "Crafted with Passion, Baked with Tradition." {
		t.Errorf("%s: tagline = %q", label, s.Tagline)
	}
	if s.Description != "Italian heritage meets modern pizzeria. Wood-fired pizzas crafted with passion and delivered fresh in 45 minutes." {
		t.Errorf("%s: description = %q", label, s.Description)
	}
	if s.Phone != "+91 9800 098 998" || s.Email != "hello@pizzaiolo.com" {
		t.Errorf("%s: phone/email = %q/%q", label, s.Phone, s.Email)
	}
	if s.AddressLine1 != "12 Silco Street, Sector 21" || s.AddressLine2 != nil {
		t.Errorf("%s: addressLine1/addressLine2 = %q/%v", label, s.AddressLine1, s.AddressLine2)
	}
	if s.City != "New Delhi" || s.State != "New Delhi" || s.PostalCode != "110001" || s.Country != "IN" {
		t.Errorf("%s: city/state/postal/country = %q/%q/%q/%q", label, s.City, s.State, s.PostalCode, s.Country)
	}
	if s.Latitude != nil || s.Longitude != nil {
		t.Errorf("%s: latitude/longitude = %v/%v, want null/null", label, s.Latitude, s.Longitude)
	}
	if s.Currency != "INR" || s.Timezone != "Asia/Kolkata" {
		t.Errorf("%s: currency/timezone = %q/%q", label, s.Currency, s.Timezone)
	}
	if s.DeliveryFeePaise != 4900 {
		t.Errorf("%s: deliveryFeePaise = %d, want 4900", label, s.DeliveryFeePaise)
	}
	if s.FreeDeliveryThresholdPaise == nil || *s.FreeDeliveryThresholdPaise != 49900 {
		t.Errorf("%s: freeDeliveryThresholdPaise = %v, want 49900", label, s.FreeDeliveryThresholdPaise)
	}
	if s.MinOrderPaise != 0 || s.EstimatedDeliveryMinutes != 45 {
		t.Errorf("%s: minOrderPaise/eta = %d/%d, want 0/45", label, s.MinOrderPaise, s.EstimatedDeliveryMinutes)
	}
	if !s.IsAcceptingOrders || !s.TaxInclusive {
		t.Errorf("%s: isAcceptingOrders/taxInclusive = %t/%t, want true/true", label, s.IsAcceptingOrders, s.TaxInclusive)
	}
	if len(s.SocialLinks) != 3 {
		t.Fatalf("%s: socialLinks = %v, want 3 links", label, s.SocialLinks)
	}
	for _, network := range []string{"instagram", "facebook", "youtube"} {
		if s.SocialLinks[network] != "#" {
			t.Errorf("%s: socialLinks[%q] = %q, want #", label, network, s.SocialLinks[network])
		}
	}
	m11AssertSeedOpeningHours(t, label, s.OpeningHours)
}

func m11AssertOpeningHoursEqual(t *testing.T, label string, got, want []m5OpeningHour) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: openingHours len = %d, want %d", label, len(got), len(want))
	}
	for i := range want {
		g, w := got[i], want[i]
		if g.DayOfWeek != w.DayOfWeek || g.DayLabel != w.DayLabel || g.IsClosed != w.IsClosed {
			t.Errorf("%s: openingHours[%d] day/label/closed = %d/%q/%t, want %d/%q/%t",
				label, i, g.DayOfWeek, g.DayLabel, g.IsClosed, w.DayOfWeek, w.DayLabel, w.IsClosed)
		}
		if (g.OpensAt == nil) != (w.OpensAt == nil) || (g.OpensAt != nil && *g.OpensAt != *w.OpensAt) {
			t.Errorf("%s: openingHours[%d] opensAt = %v, want %v", label, i, g.OpensAt, w.OpensAt)
		}
		if (g.ClosesAt == nil) != (w.ClosesAt == nil) || (g.ClosesAt != nil && *g.ClosesAt != *w.ClosesAt) {
			t.Errorf("%s: openingHours[%d] closesAt = %v, want %v", label, i, g.ClosesAt, w.ClosesAt)
		}
	}
}

// --- Tests ------------------------------------------------------------------

func TestM11AdminSettingsGetSeeded(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	versionBefore := m11CatalogVersion(t, app)

	settings := m11GetSettingsOK(t, app, token)
	m11AssertSeedSettings(t, "GET "+m11SettingsPath, settings)

	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after GET settings = %d, want %d", got, versionBefore)
	}
}

func TestM11AdminSettingsUpdateValidation(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "settings.update"))

	run := func(label string, body any, details ...string) {
		t.Helper()
		w := m11Do(t, app, token, http.MethodPatch, m11SettingsPath, body)
		m11ExpectValidation(t, label, w, details...)
	}

	run("empty body", map[string]any{}, "body|at least one field is required")

	run("aggregate invalid fields", map[string]any{
		"name":                       "   ",
		"tagline":                    nil,
		"description":                nil,
		"phone":                      "",
		"addressLine1":               nil,
		"city":                       nil,
		"state":                      " ",
		"country":                    nil,
		"email":                      "not-an-email",
		"postalCode":                 "123",
		"timezone":                   "Local",
		"latitude":                   91,
		"longitude":                  -181,
		"deliveryFeePaise":           -1,
		"freeDeliveryThresholdPaise": -5,
		"minOrderPaise":              nil,
		"estimatedDeliveryMinutes":   0,
		"isAcceptingOrders":          nil,
		"taxInclusive":               false,
		"socialLinks":                nil,
	},
		"name|must not be empty",
		"tagline|must be a string",
		"description|must be a string",
		"phone|must not be empty",
		"addressLine1|must be a string",
		"city|must be a string",
		"state|must not be empty",
		"country|must be a string",
		"email|must be a valid email address",
		"postalCode|must be exactly 6 digits",
		"timezone|must be a valid IANA timezone",
		"latitude|must be between -90 and 90",
		"longitude|must be between -180 and 180",
		"deliveryFeePaise|must be at least 0",
		"freeDeliveryThresholdPaise|must be at least 0",
		"minOrderPaise|must be an integer",
		"estimatedDeliveryMinutes|must be at least 1",
		"isAcceptingOrders|must be a boolean",
		"taxInclusive|must remain true",
		"socialLinks|must be a string map",
	)

	run("delivery fee null", map[string]any{"deliveryFeePaise": nil}, "deliveryFeePaise|must be an integer")
	run("estimated minutes null", map[string]any{"estimatedDeliveryMinutes": nil}, "estimatedDeliveryMinutes|must be an integer")
	run("min order negative", map[string]any{"minOrderPaise": -1}, "minOrderPaise|must be at least 0")
	run("email blank", map[string]any{"email": "   "}, "email|must not be empty")
	run("email invalid", map[string]any{"email": "missing-at-sign"}, "email|must be a valid email address")
	run("postal blank", map[string]any{"postalCode": "   "}, "postalCode|must not be empty")
	run("postal long", map[string]any{"postalCode": "1234567"}, "postalCode|must be exactly 6 digits")
	run("timezone blank", map[string]any{"timezone": " "}, "timezone|must not be empty")
	run("timezone unknown", map[string]any{"timezone": "Mars/Olympus"}, "timezone|must be a valid IANA timezone")
	run("latitude below range", map[string]any{"latitude": -90.5}, "latitude|must be between -90 and 90")
	run("longitude above range", map[string]any{"longitude": 180.25}, "longitude|must be between -180 and 180")
	run("tax inclusive null", map[string]any{"taxInclusive": nil}, "taxInclusive|must be a boolean")
	run("tax inclusive false", map[string]any{"taxInclusive": false}, "taxInclusive|must remain true")

	invalidBodies := []struct {
		name string
		body any
	}{
		{"name wrong type", `{"name": 123}`},
		{"delivery fee wrong type", `{"deliveryFeePaise": "4900"}`},
		{"latitude wrong type", `{"latitude": "north"}`},
		{"isAcceptingOrders wrong type", `{"isAcceptingOrders": "yes"}`},
		{"socialLinks wrong value type", `{"socialLinks": {"instagram": 5}}`},
		{"socialLinks wrong container", `{"socialLinks": []}`},
		{"unknown field", `{"unknownField": 1}`},
		{"malformed json", `{"name":`},
		{"non-object body", `[]`},
	}
	for _, tc := range invalidBodies {
		w := m11Do(t, app, token, http.MethodPatch, m11SettingsPath, tc.body)
		m11ExpectInvalidBody(t, tc.name, w)
	}

	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after validation failures = %d, want %d", got, versionBefore)
	}
	if got := len(m11AuditRows(t, app, "settings.update")); got != auditBefore {
		t.Errorf("settings.update audit rows after validation failures = %d, want %d", got, auditBefore)
	}
	m11AssertSeedSettings(t, "settings after rejected updates", m11GetSettingsOK(t, app, token))
}

func TestM11AdminSettingsUpdateSuccessEffects(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	restaurantID := m11RestaurantID(t, app)
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "settings.update"))

	oldCfg, _ := m5FetchSiteConfig(t, app)
	if oldCfg.Restaurant.Name != "Pizzaiolo" || oldCfg.DeliveryFeePaise != 4900 {
		t.Fatalf("unexpected seeded public config before update: name=%q fee=%d", oldCfg.Restaurant.Name, oldCfg.DeliveryFeePaise)
	}
	siteETag := m5AssertCacheHeaders(t, "GET /site/config before settings update", m5GetOK(t, app, "/api/v1/site/config"))
	productsETag := m5AssertCacheHeaders(t, "GET /menu/products before settings update", m5GetOK(t, app, "/api/v1/menu/products"))

	w := m11Do(t, app, token, http.MethodPatch, m11SettingsPath, map[string]any{
		"name":                       "  Pizzaiolo Prime  ",
		"tagline":                    "  Fresh & Hot  ",
		"description":                "  Wood fired  ",
		"phone":                      "  +91 1111 222 333  ",
		"email":                      "  HELLO@Example.COM  ",
		"addressLine1":               "  99 Test Road  ",
		"addressLine2":               "  Suite 5  ",
		"city":                       "  Mumbai  ",
		"state":                      "  Maharashtra  ",
		"postalCode":                 " 400001 ",
		"country":                    "  IN  ",
		"latitude":                   19.5,
		"longitude":                  72.25,
		"timezone":                   "  Asia/Kolkata  ",
		"deliveryFeePaise":           5900,
		"freeDeliveryThresholdPaise": 59900,
		"minOrderPaise":              15000,
		"estimatedDeliveryMinutes":   60,
		"isAcceptingOrders":          false,
		"taxInclusive":               true,
		"socialLinks": map[string]string{
			"instagram": "https://instagram.com/test",
			"facebook":  "https://facebook.com/test",
		},
	})
	updated, raw := m11DecodeSettings(t, "PATCH settings full update", w, http.StatusOK)
	if updated.Name != "Pizzaiolo Prime" || updated.Tagline != "Fresh & Hot" || updated.Description != "Wood fired" {
		t.Errorf("updated text fields = %q / %q / %q", updated.Name, updated.Tagline, updated.Description)
	}
	if updated.Phone != "+91 1111 222 333" || updated.Email != "hello@example.com" {
		t.Errorf("updated phone/email = %q/%q", updated.Phone, updated.Email)
	}
	if updated.AddressLine1 != "99 Test Road" || updated.AddressLine2 == nil || *updated.AddressLine2 != "Suite 5" {
		t.Errorf("updated address = %q / %v", updated.AddressLine1, updated.AddressLine2)
	}
	if updated.City != "Mumbai" || updated.State != "Maharashtra" || updated.PostalCode != "400001" || updated.Country != "IN" {
		t.Errorf("updated city/state/postal/country = %q/%q/%q/%q", updated.City, updated.State, updated.PostalCode, updated.Country)
	}
	if updated.Latitude == nil || *updated.Latitude != 19.5 || updated.Longitude == nil || *updated.Longitude != 72.25 {
		t.Errorf("updated latitude/longitude = %v/%v", updated.Latitude, updated.Longitude)
	}
	if updated.Currency != "INR" || updated.Timezone != "Asia/Kolkata" {
		t.Errorf("updated currency/timezone = %q/%q", updated.Currency, updated.Timezone)
	}
	if updated.DeliveryFeePaise != 5900 || updated.FreeDeliveryThresholdPaise == nil || *updated.FreeDeliveryThresholdPaise != 59900 {
		t.Errorf("updated fees/threshold = %d/%v", updated.DeliveryFeePaise, updated.FreeDeliveryThresholdPaise)
	}
	if updated.MinOrderPaise != 15000 || updated.EstimatedDeliveryMinutes != 60 || updated.IsAcceptingOrders || !updated.TaxInclusive {
		t.Errorf("updated delivery settings = min %d eta %d accepting %t taxInclusive %t",
			updated.MinOrderPaise, updated.EstimatedDeliveryMinutes, updated.IsAcceptingOrders, updated.TaxInclusive)
	}
	if len(updated.SocialLinks) != 2 || updated.SocialLinks["instagram"] != "https://instagram.com/test" || updated.SocialLinks["facebook"] != "https://facebook.com/test" {
		t.Errorf("updated socialLinks = %v", updated.SocialLinks)
	}
	if string(raw["addressLine2"]) != `"Suite 5"` {
		t.Errorf("updated raw addressLine2 = %s, want quoted string", raw["addressLine2"])
	}
	m11AssertSeedOpeningHours(t, "opening hours preserved after settings PATCH", updated.OpeningHours)

	versionAfterFirst := versionBefore + 1
	if got := m11CatalogVersion(t, app); got != versionAfterFirst {
		t.Errorf("catalog_version after settings PATCH = %d, want %d", got, versionAfterFirst)
	}
	rows := m11AuditRows(t, app, "settings.update")
	if len(rows) != auditBefore+1 {
		t.Fatalf("settings.update audit rows = %d, want %d", len(rows), auditBefore+1)
	}
	last := rows[len(rows)-1]
	if last.ActorUserID == nil || *last.ActorUserID != adminID {
		t.Errorf("settings.update actor = %v, want %s", last.ActorUserID, adminID)
	}
	if last.EntityType == nil || *last.EntityType != "restaurant" || last.EntityID == nil || *last.EntityID != restaurantID.String() {
		t.Errorf("settings.update entity = %v/%v, want restaurant/%s", last.EntityType, last.EntityID, restaurantID)
	}
	if got, ok := last.Metadata["catalogVersion"].(float64); !ok || int64(got) != versionAfterFirst {
		t.Errorf("settings.update metadata catalogVersion = %v, want %d", last.Metadata["catalogVersion"], versionAfterFirst)
	}

	cfg, _ := m5FetchSiteConfig(t, app)
	if cfg.Restaurant.Name != "Pizzaiolo Prime" || cfg.Restaurant.Tagline != "Fresh & Hot" || cfg.Restaurant.Description != "Wood fired" {
		t.Errorf("public restaurant text after settings PATCH = %q / %q / %q", cfg.Restaurant.Name, cfg.Restaurant.Tagline, cfg.Restaurant.Description)
	}
	if cfg.Restaurant.Email != "hello@example.com" || cfg.Restaurant.Phone != "+91 1111 222 333" ||
		cfg.Restaurant.AddressLine1 != "99 Test Road" || cfg.Restaurant.AddressLine2 == nil || *cfg.Restaurant.AddressLine2 != "Suite 5" {
		t.Errorf("public restaurant contact after settings PATCH = %+v", cfg.Restaurant)
	}
	if cfg.Restaurant.City != "Mumbai" || cfg.Restaurant.State != "Maharashtra" || cfg.Restaurant.PostalCode != "400001" {
		t.Errorf("public restaurant address after settings PATCH = %+v", cfg.Restaurant)
	}
	if cfg.Restaurant.Latitude == nil || *cfg.Restaurant.Latitude != 19.5 || cfg.Restaurant.Longitude == nil || *cfg.Restaurant.Longitude != 72.25 {
		t.Errorf("public restaurant lat/lng after settings PATCH = %v/%v", cfg.Restaurant.Latitude, cfg.Restaurant.Longitude)
	}
	if cfg.Currency != "INR" || cfg.DeliveryFeePaise != 5900 || cfg.FreeDeliveryThresholdPaise == nil || *cfg.FreeDeliveryThresholdPaise != 59900 ||
		cfg.MinOrderPaise != 15000 || cfg.EstimatedDeliveryMinutes != 60 || cfg.IsAcceptingOrders || len(cfg.SocialLinks) != 2 {
		t.Errorf("public delivery settings after PATCH = currency %q fee %d threshold %v min %d eta %d accepting %t links %v",
			cfg.Currency, cfg.DeliveryFeePaise, cfg.FreeDeliveryThresholdPaise, cfg.MinOrderPaise, cfg.EstimatedDeliveryMinutes, cfg.IsAcceptingOrders, cfg.SocialLinks)
	}
	m11AssertSeedOpeningHours(t, "public opening hours preserved after settings PATCH", cfg.OpeningHours)

	// The version bump invalidates once-fresh ETags on catalog responses.
	w = m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", siteETag))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /site/config with stale ETag after PATCH: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newSiteETag := m5AssertCacheHeaders(t, "GET /site/config after settings PATCH", w)
	if newSiteETag == siteETag {
		t.Errorf("GET /site/config ETag after PATCH = %q, want different from %q", newSiteETag, siteETag)
	}
	m5Assert304(t, "GET /site/config fresh ETag after PATCH", m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", newSiteETag)), newSiteETag)

	w = m5Get(t, app, "/api/v1/menu/products", withHeader("If-None-Match", productsETag))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /menu/products with stale ETag after PATCH: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newProductsETag := m5AssertCacheHeaders(t, "GET /menu/products after settings PATCH", w)
	if newProductsETag == productsETag {
		t.Errorf("GET /menu/products ETag after PATCH = %q, want different from %q", newProductsETag, productsETag)
	}

	pepsiID := m11ProductIDString(t, app, "pepsi")
	quote, _ := m6QuoteOK(t, app, m6Items(m6SimpleItem(pepsiID, 1)))
	threshold := int64(59900)
	m6AssertSummary(t, "quote after settings PATCH", quote, m6Summary{
		Subtotal:   6000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      11900,
		Currency:   "INR",
		Threshold:  &threshold,
		AmountFree: 53900,
		MinOrder:   15000,
		AmountMin:  9000,
		ETA:        60,
	})

	// Second PATCH clears nullable fields and blank optional text.
	versionBeforeSecond := m11CatalogVersion(t, app)
	auditBeforeSecond := len(m11AuditRows(t, app, "settings.update"))
	w = m11Do(t, app, token, http.MethodPatch, m11SettingsPath, map[string]any{
		"tagline":                    "",
		"description":                "   ",
		"addressLine2":               "   ",
		"freeDeliveryThresholdPaise": nil,
		"latitude":                   nil,
		"longitude":                  nil,
		"socialLinks":                map[string]string{},
	})
	cleared, rawCleared := m11DecodeSettings(t, "PATCH settings clear nullable fields", w, http.StatusOK)
	if cleared.Tagline != "" || cleared.Description != "" {
		t.Errorf("cleared tagline/description = %q/%q, want empty", cleared.Tagline, cleared.Description)
	}
	if cleared.AddressLine2 != nil || cleared.FreeDeliveryThresholdPaise != nil || cleared.Latitude != nil || cleared.Longitude != nil {
		t.Errorf("cleared nullable fields = addressLine2 %v threshold %v lat %v lng %v, want null",
			cleared.AddressLine2, cleared.FreeDeliveryThresholdPaise, cleared.Latitude, cleared.Longitude)
	}
	if cleared.SocialLinks == nil || len(cleared.SocialLinks) != 0 {
		t.Errorf("cleared socialLinks = %v, want empty object", cleared.SocialLinks)
	}
	for _, key := range []string{"addressLine2", "freeDeliveryThresholdPaise", "latitude", "longitude"} {
		if string(rawCleared[key]) != "null" {
			t.Errorf("cleared raw %s = %s, want null", key, rawCleared[key])
		}
	}
	if string(rawCleared["socialLinks"]) != "{}" {
		t.Errorf("cleared raw socialLinks = %s, want {}", rawCleared["socialLinks"])
	}
	if cleared.Name != "Pizzaiolo Prime" || cleared.DeliveryFeePaise != 5900 || cleared.MinOrderPaise != 15000 ||
		cleared.EstimatedDeliveryMinutes != 60 || cleared.IsAcceptingOrders || !cleared.TaxInclusive {
		t.Errorf("non-cleared settings changed unexpectedly: %+v", cleared)
	}
	m11AssertSeedOpeningHours(t, "opening hours preserved after second settings PATCH", cleared.OpeningHours)

	versionAfterSecond := versionBeforeSecond + 1
	if got := m11CatalogVersion(t, app); got != versionAfterSecond {
		t.Errorf("catalog_version after second settings PATCH = %d, want %d", got, versionAfterSecond)
	}
	rows = m11AuditRows(t, app, "settings.update")
	if len(rows) != auditBeforeSecond+1 {
		t.Fatalf("settings.update audit rows after second PATCH = %d, want %d", len(rows), auditBeforeSecond+1)
	}
	last = rows[len(rows)-1]
	if last.ActorUserID == nil || *last.ActorUserID != adminID || last.EntityType == nil || *last.EntityType != "restaurant" ||
		last.EntityID == nil || *last.EntityID != restaurantID.String() {
		t.Errorf("second settings.update audit row = %+v", last)
	}
	if got, ok := last.Metadata["catalogVersion"].(float64); !ok || int64(got) != versionAfterSecond {
		t.Errorf("second settings.update metadata catalogVersion = %v, want %d", last.Metadata["catalogVersion"], versionAfterSecond)
	}

	cfg, _ = m5FetchSiteConfig(t, app)
	if cfg.Restaurant.Tagline != "" || cfg.Restaurant.Description != "" || cfg.Restaurant.AddressLine2 != nil ||
		cfg.Restaurant.Latitude != nil || cfg.Restaurant.Longitude != nil {
		t.Errorf("public config after clearing nullable text/location = %+v", cfg.Restaurant)
	}
	if cfg.FreeDeliveryThresholdPaise != nil {
		t.Errorf("public freeDeliveryThresholdPaise = %v, want null", cfg.FreeDeliveryThresholdPaise)
	}
	if cfg.SocialLinks == nil || len(cfg.SocialLinks) != 0 {
		t.Errorf("public socialLinks after clear = %v, want empty map", cfg.SocialLinks)
	}

	quote, _ = m6QuoteOK(t, app, m6Items(m6SimpleItem(pepsiID, 1)))
	m6AssertSummary(t, "quote after clearing threshold", quote, m6Summary{
		Subtotal:   6000,
		Fee:        5900,
		Discount:   0,
		Tax:        0,
		Total:      11900,
		Currency:   "INR",
		Threshold:  nil,
		AmountFree: 0,
		MinOrder:   15000,
		AmountMin:  9000,
		ETA:        60,
	})
}

func TestM11AdminOpeningHoursValidation(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "opening_hours.update"))

	validEntries := func() []map[string]any {
		entries := make([]map[string]any, 0, 7)
		for day := 0; day < 7; day++ {
			entries = append(entries, map[string]any{
				"dayOfWeek": day,
				"isClosed":  false,
				"opensAt":   "10:00",
				"closesAt":  "22:00",
			})
		}
		return entries
	}
	run := func(label string, body any, details ...string) {
		t.Helper()
		w := m11Do(t, app, token, http.MethodPut, m11OpeningHoursPath, body)
		m11ExpectValidation(t, label, w, details...)
	}

	run("empty body", map[string]any{},
		"hours|must contain exactly 7 entries",
		"hours|must include dayOfWeek 0",
		"hours|must include dayOfWeek 1",
		"hours|must include dayOfWeek 2",
		"hours|must include dayOfWeek 3",
		"hours|must include dayOfWeek 4",
		"hours|must include dayOfWeek 5",
		"hours|must include dayOfWeek 6",
	)

	run("six entries", map[string]any{"hours": validEntries()[:6]},
		"hours|must contain exactly 7 entries",
		"hours|must include dayOfWeek 6",
	)

	entries := validEntries()
	entries[1]["dayOfWeek"] = 0
	run("duplicate day", map[string]any{"hours": entries},
		"hours[1].dayOfWeek|must be unique",
		"hours|must include dayOfWeek 1",
	)

	entries = validEntries()
	entries[0]["dayOfWeek"] = 7
	run("day out of range", map[string]any{"hours": entries},
		"hours[0].dayOfWeek|must be between 0 and 6",
		"hours|must include dayOfWeek 0",
	)

	entries = validEntries()
	delete(entries[0], "dayOfWeek")
	run("missing dayOfWeek", map[string]any{"hours": entries},
		"hours[0].dayOfWeek|is required",
		"hours|must include dayOfWeek 0",
	)

	entries = validEntries()
	delete(entries[0], "isClosed")
	run("missing isClosed", map[string]any{"hours": entries}, "hours[0].isClosed|is required")

	entries = validEntries()
	entries[0] = map[string]any{"dayOfWeek": 0, "isClosed": true, "opensAt": "10:00", "closesAt": "22:00"}
	run("closed with times", map[string]any{"hours": entries},
		"hours[0].opensAt|must be null when isClosed is true",
		"hours[0].closesAt|must be null when isClosed is true",
	)

	entries = validEntries()
	entries[0] = map[string]any{"dayOfWeek": 0, "isClosed": false}
	run("open missing times", map[string]any{"hours": entries},
		"hours[0].opensAt|is required when isClosed is false",
		"hours[0].closesAt|is required when isClosed is false",
	)

	entries = validEntries()
	entries[0] = map[string]any{"dayOfWeek": 0, "isClosed": false, "opensAt": "9:00", "closesAt": "24:00"}
	run("bad time format", map[string]any{"hours": entries},
		"hours[0].opensAt|must be a HH:MM time",
		"hours[0].closesAt|must be a HH:MM time",
	)

	entries = validEntries()
	entries[0] = map[string]any{"dayOfWeek": 0, "isClosed": false, "opensAt": "10:00", "closesAt": "10:00"}
	run("equal times", map[string]any{"hours": entries}, "hours[0].closesAt|must differ from opensAt")

	entries = validEntries()
	entries[0]["extra"] = 1
	unknownEntry := map[string]any{"hours": entries}
	entries = validEntries()
	entries[0]["dayOfWeek"] = "Monday"
	wrongEntryType := map[string]any{"hours": entries}

	for _, tc := range []struct {
		name string
		body any
	}{
		{"unknown top-level field", map[string]any{"hours": validEntries(), "extra": 1}},
		{"unknown entry field", unknownEntry},
		{"wrong entry field type", wrongEntryType},
		{"hours wrong type", map[string]any{"hours": "nope"}},
		{"malformed json", `{"hours":`},
		{"non-object body", `[]`},
	} {
		w := m11Do(t, app, token, http.MethodPut, m11OpeningHoursPath, tc.body)
		m11ExpectInvalidBody(t, tc.name, w)
	}

	if got := m11CatalogVersion(t, app); got != versionBefore {
		t.Errorf("catalog_version after opening-hours validation failures = %d, want %d", got, versionBefore)
	}
	if got := len(m11AuditRows(t, app, "opening_hours.update")); got != auditBefore {
		t.Errorf("opening_hours.update audit rows after validation failures = %d, want %d", got, auditBefore)
	}
	settings := m11GetSettingsOK(t, app, token)
	m11AssertSeedOpeningHours(t, "admin opening hours after rejected PUTs", settings.OpeningHours)
}

func TestM11AdminOpeningHoursReplaceAndWrap(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	restaurantID := m11RestaurantID(t, app)
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "opening_hours.update"))

	siteETag := m5AssertCacheHeaders(t, "GET /site/config before hours PUT", m5GetOK(t, app, "/api/v1/site/config"))
	categoriesETag := m5AssertCacheHeaders(t, "GET /menu/categories before hours PUT", m5GetOK(t, app, "/api/v1/menu/categories"))

	w := m11Do(t, app, token, http.MethodPut, m11OpeningHoursPath, map[string]any{
		"hours": []map[string]any{
			{"dayOfWeek": 0, "isClosed": true},
			{"dayOfWeek": 1, "isClosed": false, "opensAt": "22:00", "closesAt": "02:00"},
			{"dayOfWeek": 2, "isClosed": false, "opensAt": "11:00", "closesAt": "23:00"},
			{"dayOfWeek": 3, "isClosed": false, "opensAt": "11:00", "closesAt": "23:00"},
			{"dayOfWeek": 4, "isClosed": false, "opensAt": "11:00", "closesAt": "23:00"},
			{"dayOfWeek": 5, "isClosed": false, "opensAt": "11:00", "closesAt": "00:00"},
			{"dayOfWeek": 6, "isClosed": false, "opensAt": "11:00", "closesAt": "00:00"},
		},
	})
	updated, _ := m11DecodeSettings(t, "PUT opening hours mixed and wrap", w, http.StatusOK)
	strPtr := func(v string) *string { return &v }
	wantHours := []m5OpeningHour{
		{DayOfWeek: 0, DayLabel: "Sunday", IsClosed: true},
		{DayOfWeek: 1, DayLabel: "Monday", OpensAt: strPtr("22:00"), ClosesAt: strPtr("02:00")},
		{DayOfWeek: 2, DayLabel: "Tuesday", OpensAt: strPtr("11:00"), ClosesAt: strPtr("23:00")},
		{DayOfWeek: 3, DayLabel: "Wednesday", OpensAt: strPtr("11:00"), ClosesAt: strPtr("23:00")},
		{DayOfWeek: 4, DayLabel: "Thursday", OpensAt: strPtr("11:00"), ClosesAt: strPtr("23:00")},
		{DayOfWeek: 5, DayLabel: "Friday", OpensAt: strPtr("11:00"), ClosesAt: strPtr("00:00")},
		{DayOfWeek: 6, DayLabel: "Saturday", OpensAt: strPtr("11:00"), ClosesAt: strPtr("00:00")},
	}
	m11AssertOpeningHoursEqual(t, "PUT opening hours response", updated.OpeningHours, wantHours)
	if updated.Name != "Pizzaiolo" || updated.DeliveryFeePaise != 4900 || updated.FreeDeliveryThresholdPaise == nil || *updated.FreeDeliveryThresholdPaise != 49900 {
		t.Errorf("non-hour settings changed by opening-hours PUT: name=%q fee=%d threshold=%v",
			updated.Name, updated.DeliveryFeePaise, updated.FreeDeliveryThresholdPaise)
	}

	versionAfter := versionBefore + 1
	if got := m11CatalogVersion(t, app); got != versionAfter {
		t.Errorf("catalog_version after opening-hours PUT = %d, want %d", got, versionAfter)
	}
	rows := m11AuditRows(t, app, "opening_hours.update")
	if len(rows) != auditBefore+1 {
		t.Fatalf("opening_hours.update audit rows = %d, want %d", len(rows), auditBefore+1)
	}
	last := rows[len(rows)-1]
	if last.ActorUserID == nil || *last.ActorUserID != adminID {
		t.Errorf("opening_hours.update actor = %v, want %s", last.ActorUserID, adminID)
	}
	if last.EntityType == nil || *last.EntityType != "restaurant" || last.EntityID == nil || *last.EntityID != restaurantID.String() {
		t.Errorf("opening_hours.update entity = %v/%v, want restaurant/%s", last.EntityType, last.EntityID, restaurantID)
	}
	if got, ok := last.Metadata["catalogVersion"].(float64); !ok || int64(got) != versionAfter {
		t.Errorf("opening_hours.update metadata catalogVersion = %v, want %d", last.Metadata["catalogVersion"], versionAfter)
	}

	cfg, _ := m5FetchSiteConfig(t, app)
	m11AssertOpeningHoursEqual(t, "public opening hours after PUT", cfg.OpeningHours, wantHours)
	if cfg.Restaurant.Name != "Pizzaiolo" || cfg.DeliveryFeePaise != 4900 {
		t.Errorf("public config changed outside opening hours: name=%q fee=%d", cfg.Restaurant.Name, cfg.DeliveryFeePaise)
	}
	adminSettings := m11GetSettingsOK(t, app, token)
	m11AssertOpeningHoursEqual(t, "admin opening hours after PUT", adminSettings.OpeningHours, wantHours)

	w = m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", siteETag))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /site/config with stale ETag after hours PUT: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newSiteETag := m5AssertCacheHeaders(t, "GET /site/config after hours PUT", w)
	if newSiteETag == siteETag {
		t.Errorf("GET /site/config ETag after hours PUT = %q, want different from %q", newSiteETag, siteETag)
	}
	m5Assert304(t, "GET /site/config fresh ETag after hours PUT", m5Get(t, app, "/api/v1/site/config", withHeader("If-None-Match", newSiteETag)), newSiteETag)
	w = m5Get(t, app, "/api/v1/menu/categories", withHeader("If-None-Match", categoriesETag))
	if w.Code != http.StatusOK {
		t.Fatalf("GET /menu/categories with stale ETag after hours PUT: status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
	newCategoriesETag := m5AssertCacheHeaders(t, "GET /menu/categories after hours PUT", w)
	if newCategoriesETag == categoriesETag {
		t.Errorf("GET /menu/categories ETag after hours PUT = %q, want different from %q", newCategoriesETag, categoriesETag)
	}
}

func TestM11AdminOpeningHoursOpenWindowIsOpenNow(t *testing.T) {
	app := m11NewApp(t)
	token := m11AdminToken(t, app)
	adminID := m11AdminUserID(t, app)
	restaurantID := m11RestaurantID(t, app)
	versionBefore := m11CatalogVersion(t, app)
	auditBefore := len(m11AuditRows(t, app, "opening_hours.update"))

	loc := m5Kolkata(t)
	nowMinutes := m5ISTMinutes(time.Now(), loc)
	opens := m5HM(nowMinutes - 2)
	closes := m5HM(nowMinutes + 2)
	entries := make([]map[string]any, 0, 7)
	for day := 0; day < 7; day++ {
		entries = append(entries, map[string]any{
			"dayOfWeek": day,
			"isClosed":  false,
			"opensAt":   opens,
			"closesAt":  closes,
		})
	}
	w := m11Do(t, app, token, http.MethodPut, m11OpeningHoursPath, map[string]any{"hours": entries})
	updated, _ := m11DecodeSettings(t, "PUT opening hours around now", w, http.StatusOK)
	if len(updated.OpeningHours) != 7 {
		t.Fatalf("opening hours len after around-now PUT = %d, want 7", len(updated.OpeningHours))
	}
	for i, hour := range updated.OpeningHours {
		if hour.DayOfWeek != i || hour.IsClosed || hour.OpensAt == nil || *hour.OpensAt != opens || hour.ClosesAt == nil || *hour.ClosesAt != closes {
			t.Errorf("openingHours[%d] = day %d closed %t %v-%v, want day %d open %s-%s",
				i, hour.DayOfWeek, hour.IsClosed, hour.OpensAt, hour.ClosesAt, i, opens, closes)
		}
	}
	cfg, _ := m5FetchSiteConfig(t, app)
	if !cfg.IsOpenNow {
		t.Errorf("public isOpenNow = false inside %s-%s window around now, want true", opens, closes)
	}
	for i, hour := range cfg.OpeningHours {
		if hour.OpensAt == nil || *hour.OpensAt != opens || hour.ClosesAt == nil || *hour.ClosesAt != closes {
			t.Errorf("public openingHours[%d] = %v-%v, want %s-%s", i, hour.OpensAt, hour.ClosesAt, opens, closes)
		}
	}

	versionAfter := versionBefore + 1
	if got := m11CatalogVersion(t, app); got != versionAfter {
		t.Errorf("catalog_version after around-now PUT = %d, want %d", got, versionAfter)
	}
	rows := m11AuditRows(t, app, "opening_hours.update")
	if len(rows) != auditBefore+1 {
		t.Fatalf("opening_hours.update audit rows = %d, want %d", len(rows), auditBefore+1)
	}
	last := rows[len(rows)-1]
	if last.ActorUserID == nil || *last.ActorUserID != adminID ||
		last.EntityType == nil || *last.EntityType != "restaurant" ||
		last.EntityID == nil || *last.EntityID != restaurantID.String() {
		t.Errorf("around-now opening_hours.update audit row = %+v", last)
	}
	if got, ok := last.Metadata["catalogVersion"].(float64); !ok || int64(got) != versionAfter {
		t.Errorf("around-now opening_hours.update metadata catalogVersion = %v, want %d", last.Metadata["catalogVersion"], versionAfter)
	}
}
