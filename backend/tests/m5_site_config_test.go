package tests

import (
	"net/http"
	"testing"
	"time"
)

func TestM5SiteConfigSeededValues(t *testing.T) {
	app := newM5App(t)
	cfg, _ := m5FetchSiteConfig(t, app) // exact key sets asserted in helper

	restaurant := cfg.Restaurant
	if restaurant.Name != "Pizzaiolo" {
		t.Errorf("restaurant.name = %q, want Pizzaiolo", restaurant.Name)
	}
	if restaurant.Tagline == "" {
		t.Errorf("restaurant.tagline must be non-empty")
	}
	if restaurant.Description == "" {
		t.Errorf("restaurant.description must be non-empty")
	}
	if restaurant.Phone != "+91 9800 098 998" {
		t.Errorf("restaurant.phone = %q, want %q", restaurant.Phone, "+91 9800 098 998")
	}
	if restaurant.Email != "hello@pizzaiolo.com" {
		t.Errorf("restaurant.email = %q, want hello@pizzaiolo.com", restaurant.Email)
	}
	if restaurant.AddressLine1 != "12 Silco Street, Sector 21" {
		t.Errorf("restaurant.addressLine1 = %q", restaurant.AddressLine1)
	}
	if restaurant.AddressLine2 != nil {
		t.Errorf("restaurant.addressLine2 = %v, want null", *restaurant.AddressLine2)
	}
	if restaurant.City != "New Delhi" || restaurant.State != "New Delhi" || restaurant.PostalCode != "110001" || restaurant.Country != "IN" {
		t.Errorf("restaurant city/state/postal/country = %q/%q/%q/%q", restaurant.City, restaurant.State, restaurant.PostalCode, restaurant.Country)
	}
	if restaurant.Latitude != nil || restaurant.Longitude != nil {
		t.Errorf("restaurant latitude/longitude must be null, got %v/%v", restaurant.Latitude, restaurant.Longitude)
	}
	if restaurant.Currency != "INR" || restaurant.Timezone != "Asia/Kolkata" {
		t.Errorf("restaurant currency/timezone = %q/%q", restaurant.Currency, restaurant.Timezone)
	}

	if cfg.Currency != "INR" {
		t.Errorf("currency = %q, want INR", cfg.Currency)
	}
	if cfg.DeliveryFeePaise != 4900 {
		t.Errorf("deliveryFeePaise = %d, want 4900", cfg.DeliveryFeePaise)
	}
	if cfg.FreeDeliveryThresholdPaise == nil || *cfg.FreeDeliveryThresholdPaise != 49900 {
		t.Errorf("freeDeliveryThresholdPaise = %v, want 49900", cfg.FreeDeliveryThresholdPaise)
	}
	if cfg.MinOrderPaise != 0 {
		t.Errorf("minOrderPaise = %d, want 0", cfg.MinOrderPaise)
	}
	if cfg.EstimatedDeliveryMinutes != 45 {
		t.Errorf("estimatedDeliveryMinutes = %d, want 45", cfg.EstimatedDeliveryMinutes)
	}
	if !cfg.IsAcceptingOrders {
		t.Errorf("isAcceptingOrders = false, want true")
	}
	// isOpenNow is present (exact-key assertion) and a bool; its value depends
	// on the wall clock, so only the dedicated window tests below assert it.
	for _, network := range []string{"instagram", "facebook", "youtube"} {
		if cfg.SocialLinks[network] != "#" {
			t.Errorf("socialLinks[%q] = %q, want #", network, cfg.SocialLinks[network])
		}
	}
	if len(cfg.SocialLinks) != 3 {
		t.Errorf("socialLinks = %v, want exactly instagram/facebook/youtube", cfg.SocialLinks)
	}

	wantHours := []struct {
		label       string
		opens, shut string
	}{
		{"Sunday", "12:00", "22:00"},
		{"Monday", "11:00", "23:00"},
		{"Tuesday", "11:00", "23:00"},
		{"Wednesday", "11:00", "23:00"},
		{"Thursday", "11:00", "23:00"},
		{"Friday", "11:00", "00:00"},
		{"Saturday", "11:00", "00:00"},
	}
	if len(cfg.OpeningHours) != len(wantHours) {
		t.Fatalf("openingHours length = %d, want 7", len(cfg.OpeningHours))
	}
	for i, want := range wantHours {
		hour := cfg.OpeningHours[i]
		if hour.DayOfWeek != i {
			t.Errorf("openingHours[%d].dayOfWeek = %d, want %d", i, hour.DayOfWeek, i)
		}
		if hour.DayLabel != want.label {
			t.Errorf("openingHours[%d].dayLabel = %q, want %q", i, hour.DayLabel, want.label)
		}
		if hour.IsClosed {
			t.Errorf("openingHours[%d] (%s) isClosed = true, want false (seeded open)", i, want.label)
		}
		if hour.OpensAt == nil || *hour.OpensAt != want.opens {
			t.Errorf("openingHours[%d].opensAt = %v, want %q", i, hour.OpensAt, want.opens)
		}
		if hour.ClosesAt == nil || *hour.ClosesAt != want.shut {
			t.Errorf("openingHours[%d].closesAt = %v, want %q", i, hour.ClosesAt, want.shut)
		}
	}
}

func TestM5SiteConfigIsOpenNowAllClosed(t *testing.T) {
	app := newM5App(t)
	m5Exec(t, app, `UPDATE opening_hours SET is_closed = true, opens_at = NULL, closes_at = NULL`)
	m5BumpCatalogVersion(t, app)

	cfg, _ := m5FetchSiteConfig(t, app)
	if cfg.IsOpenNow {
		t.Errorf("isOpenNow = true with every day closed, want false")
	}
	for i, hour := range cfg.OpeningHours {
		if !hour.IsClosed || hour.OpensAt != nil || hour.ClosesAt != nil {
			t.Errorf("openingHours[%d] = closed=%t opens=%v closes=%v, want closed with null times", i, hour.IsClosed, hour.OpensAt, hour.ClosesAt)
		}
	}
}

func TestM5SiteConfigIsOpenNowOpenWindow(t *testing.T) {
	app := newM5App(t)
	loc := m5Kolkata(t)
	nowMinutes := m5ISTMinutes(time.Now(), loc)
	opens := m5HM(nowMinutes + 1439) // now - 1 min
	closes := m5HM(nowMinutes + 1)   // now + 1 min (2-minute window, may cross midnight)
	m5Exec(t, app, `UPDATE opening_hours SET is_closed = false, opens_at = $1::time, closes_at = $2::time`, opens, closes)
	m5BumpCatalogVersion(t, app)

	cfg, _ := m5FetchSiteConfig(t, app)
	if !cfg.IsOpenNow {
		t.Errorf("isOpenNow = false inside %s-%s window around now, want true", opens, closes)
	}
	for i, hour := range cfg.OpeningHours {
		if hour.OpensAt == nil || *hour.OpensAt != opens || hour.ClosesAt == nil || *hour.ClosesAt != closes {
			t.Errorf("openingHours[%d] times = %v-%v, want %s-%s", i, hour.OpensAt, hour.ClosesAt, opens, closes)
		}
	}
}

func TestM5SiteConfigIsOpenNowClosedWindow(t *testing.T) {
	app := newM5App(t)
	loc := m5Kolkata(t)
	now := time.Now().In(loc)
	nowMinutes := now.Hour()*60 + now.Minute()
	today := int(now.Weekday())

	// Only today's row is open, in a window starting 2h after now. Every other
	// day (including yesterday, whose overnight window would otherwise carry
	// into today) is closed, so "now" is unambiguously outside opening hours.
	// The close is t+180 (not t+60): with all rows identical, opens=t+120 /
	// closes=t+60 forms a 23-hour overnight window that legitimately contains
	// now via the previous day's row.
	opens := m5HM(nowMinutes + 120)
	closes := m5HM(nowMinutes + 180)
	m5Exec(t, app, `UPDATE opening_hours SET is_closed = true, opens_at = NULL, closes_at = NULL`)
	m5Exec(t, app, `UPDATE opening_hours SET is_closed = false, opens_at = $1::time, closes_at = $2::time WHERE day_of_week = $3`, opens, closes, int16(today))
	m5BumpCatalogVersion(t, app)

	cfg, _ := m5FetchSiteConfig(t, app)
	if cfg.IsOpenNow {
		t.Errorf("isOpenNow = true outside today's %s-%s window (now=%s), want false", opens, closes, now.Format("15:04"))
	}
}

func TestM5SiteConfigPublicNoAuth(t *testing.T) {
	app := newM5App(t)
	// No Authorization header on any of these requests anywhere in M5; assert
	// explicitly here that an anonymous request succeeds and carries no 401.
	w := app.do(t, http.MethodGet, "/api/v1/site/config", nil)
	if w.Code != http.StatusOK {
		t.Fatalf("anonymous GET /site/config status = %d, want 200 (body=%q)", w.Code, w.Body.String())
	}
}
