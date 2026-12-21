package admin

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/catalog"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const minutesPerDay = 24 * 60

var (
	settingsPostalCodePattern = regexp.MustCompile(`^[0-9]{6}$`)
	openingTimePattern        = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)
	adminDayLabels            = [7]string{
		"Sunday",
		"Monday",
		"Tuesday",
		"Wednesday",
		"Thursday",
		"Friday",
		"Saturday",
	}
)

func adminMicrosToMinuteOfDay(micros int64) int {
	return int(micros/60_000_000) % minutesPerDay
}

func adminTimeOfDayString(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	minutes := adminMicrosToMinuteOfDay(t.Microseconds)
	if minutes < 0 || minutes > minutesPerDay {
		return nil
	}
	value := fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
	return &value
}

func adminOpeningHourDTO(row sqlc.OpeningHour) catalog.OpeningHour {
	label := ""
	if row.DayOfWeek >= 0 && int(row.DayOfWeek) < len(adminDayLabels) {
		label = adminDayLabels[row.DayOfWeek]
	}
	dto := catalog.OpeningHour{
		DayOfWeek: int(row.DayOfWeek),
		DayLabel:  label,
		IsClosed:  row.IsClosed,
	}
	if !row.IsClosed {
		dto.OpensAt = adminTimeOfDayString(row.OpensAt)
		dto.ClosesAt = adminTimeOfDayString(row.ClosesAt)
	}
	return dto
}

func adminSettingsDTO(row sqlc.Restaurant, hourRows []sqlc.OpeningHour) (AdminSettings, error) {
	links, err := decodeStringMap(row.SocialLinks)
	if err != nil {
		return AdminSettings{}, err
	}
	sort.SliceStable(hourRows, func(i, j int) bool {
		return hourRows[i].DayOfWeek < hourRows[j].DayOfWeek
	})
	hours := make([]catalog.OpeningHour, 0, len(hourRows))
	for _, hourRow := range hourRows {
		hours = append(hours, adminOpeningHourDTO(hourRow))
	}
	return AdminSettings{
		RestaurantInfo: catalog.RestaurantInfo{
			Name:         row.Name,
			Tagline:      row.Tagline,
			Description:  row.Description,
			Phone:        row.Phone,
			Email:        row.Email,
			AddressLine1: row.AddressLine1,
			AddressLine2: textPointer(row.AddressLine2),
			City:         row.City,
			State:        row.State,
			PostalCode:   row.PostalCode,
			Country:      row.Country,
			Latitude:     numericPointer(row.Latitude),
			Longitude:    numericPointer(row.Longitude),
			Currency:     row.Currency,
			Timezone:     row.Timezone,
		},
		OpeningHours:               hours,
		DeliveryFeePaise:           row.DeliveryFeePaise,
		FreeDeliveryThresholdPaise: int8Pointer(row.FreeDeliveryThresholdPaise),
		MinOrderPaise:              row.MinOrderPaise,
		EstimatedDeliveryMinutes:   int(row.EstimatedDeliveryMinutes),
		IsAcceptingOrders:          row.IsAcceptingOrders,
		TaxInclusive:               row.TaxInclusive,
		SocialLinks:                links,
	}, nil
}

// GetSettings returns the restaurant identity, delivery settings and weekly
// opening hours for the admin settings view.
func (s *Service) GetSettings(ctx context.Context) (AdminSettings, error) {
	row, err := s.q.GetRestaurant(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_get", err)
	}
	hourRows, err := s.q.ListOpeningHours(ctx, row.ID)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_hours", err)
	}
	settings, err := adminSettingsDTO(row, hourRows)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_map", err)
	}
	return settings, nil
}

type optionalString struct {
	set   bool
	null  bool
	value string
}

func parseStringSetting(name string, field optionalField[string], nullable, nonEmpty bool, details *[]response.Detail) optionalString {
	if !field.Set {
		return optionalString{}
	}
	if field.Null {
		if nullable {
			return optionalString{set: true, null: true}
		}
		*details = append(*details, response.Detail{Field: name, Issue: "must be a string"})
		return optionalString{}
	}
	trimmed := strings.TrimSpace(field.Value)
	if nonEmpty && trimmed == "" {
		*details = append(*details, response.Detail{Field: name, Issue: "must not be empty"})
		return optionalString{}
	}
	if nullable && trimmed == "" {
		return optionalString{set: true, null: true}
	}
	return optionalString{set: true, value: trimmed}
}

type optionalInt64 struct {
	set   bool
	null  bool
	value int64
}

func parseInt64Setting(name string, field optionalField[int64], nullable bool, minimum int64, details *[]response.Detail) optionalInt64 {
	if !field.Set {
		return optionalInt64{}
	}
	if field.Null {
		if nullable {
			return optionalInt64{set: true, null: true}
		}
		*details = append(*details, response.Detail{Field: name, Issue: "must be an integer"})
		return optionalInt64{}
	}
	if field.Value < minimum {
		*details = append(*details, response.Detail{Field: name, Issue: fmt.Sprintf("must be at least %d", minimum)})
		return optionalInt64{}
	}
	return optionalInt64{set: true, value: field.Value}
}

type optionalNumber struct {
	set   bool
	null  bool
	value float64
}

func parseNumberSetting(name string, field optionalField[float64], nullable bool, min, max float64, details *[]response.Detail) optionalNumber {
	if !field.Set {
		return optionalNumber{}
	}
	if field.Null {
		if nullable {
			return optionalNumber{set: true, null: true}
		}
		*details = append(*details, response.Detail{Field: name, Issue: "must be a number"})
		return optionalNumber{}
	}
	if math.IsNaN(field.Value) || math.IsInf(field.Value, 0) || field.Value < min || field.Value > max {
		*details = append(*details, response.Detail{Field: name, Issue: fmt.Sprintf("must be between %g and %g", min, max)})
		return optionalNumber{}
	}
	return optionalNumber{set: true, value: field.Value}
}

func parseBoolSetting(name string, field optionalField[bool], details *[]response.Detail) (bool, bool) {
	if !field.Set {
		return false, false
	}
	if field.Null {
		*details = append(*details, response.Detail{Field: name, Issue: "must be a boolean"})
		return false, false
	}
	return field.Value, true
}

func numericValue(v *float64) pgtype.Numeric {
	if v == nil {
		return pgtype.Numeric{}
	}
	return pgtype.Numeric{
		Int:   big.NewInt(int64(math.Round(*v * 1e6))),
		Exp:   -6,
		Valid: true,
	}
}

// UpdateSettings applies a partial restaurant/settings update (D85). Every
// write bumps catalog_version via UpdateRestaurantSettings.
func (s *Service) UpdateSettings(ctx context.Context, adminID uuid.UUID, req SettingsUpdateRequest) (AdminSettings, error) {
	if !req.hasAny() {
		return AdminSettings{}, validationError(response.Detail{Field: "body", Issue: "at least one field is required"})
	}
	var details []response.Detail

	name := parseStringSetting("name", req.Name, false, true, &details)
	tagline := parseStringSetting("tagline", req.Tagline, false, false, &details)
	description := parseStringSetting("description", req.Description, false, false, &details)
	phone := parseStringSetting("phone", req.Phone, false, true, &details)
	addressLine1 := parseStringSetting("addressLine1", req.AddressLine1, false, true, &details)
	addressLine2 := parseStringSetting("addressLine2", req.AddressLine2, true, false, &details)
	city := parseStringSetting("city", req.City, false, true, &details)
	state := parseStringSetting("state", req.State, false, true, &details)
	country := parseStringSetting("country", req.Country, false, true, &details)

	email := parseStringSetting("email", req.Email, false, true, &details)
	if email.set {
		normalized := auth.NormalizeEmail(email.value)
		if err := auth.ValidateEmail(normalized); err != nil {
			details = append(details, response.Detail{Field: "email", Issue: "must be a valid email address"})
			email.set = false
		} else {
			email.value = normalized
		}
	}

	postalCode := parseStringSetting("postalCode", req.PostalCode, false, true, &details)
	if postalCode.set && !settingsPostalCodePattern.MatchString(postalCode.value) {
		details = append(details, response.Detail{Field: "postalCode", Issue: "must be exactly 6 digits"})
		postalCode.set = false
	}

	timezone := parseStringSetting("timezone", req.Timezone, false, true, &details)
	if timezone.set {
		if timezone.value == "Local" || mustLoadLocation(timezone.value) == nil {
			details = append(details, response.Detail{Field: "timezone", Issue: "must be a valid IANA timezone"})
			timezone.set = false
		}
	}

	latitude := parseNumberSetting("latitude", req.Latitude, true, -90, 90, &details)
	longitude := parseNumberSetting("longitude", req.Longitude, true, -180, 180, &details)
	deliveryFee := parseInt64Setting("deliveryFeePaise", req.DeliveryFeePaise, false, 0, &details)
	freeThreshold := parseInt64Setting("freeDeliveryThresholdPaise", req.FreeDeliveryThresholdPaise, true, 0, &details)
	minOrder := parseInt64Setting("minOrderPaise", req.MinOrderPaise, false, 0, &details)
	estimatedMinutes := 0
	estimatedMinutesSet := false
	if req.EstimatedDeliveryMinutes.Set {
		if req.EstimatedDeliveryMinutes.Null {
			details = append(details, response.Detail{Field: "estimatedDeliveryMinutes", Issue: "must be an integer"})
		} else if req.EstimatedDeliveryMinutes.Value < 1 {
			details = append(details, response.Detail{Field: "estimatedDeliveryMinutes", Issue: "must be at least 1"})
		} else {
			estimatedMinutes = req.EstimatedDeliveryMinutes.Value
			estimatedMinutesSet = true
		}
	}
	isAcceptingOrders, acceptingSet := parseBoolSetting("isAcceptingOrders", req.IsAcceptingOrders, &details)
	taxInclusive, taxSet := parseBoolSetting("taxInclusive", req.TaxInclusive, &details)
	if taxSet && !taxInclusive {
		details = append(details, response.Detail{Field: "taxInclusive", Issue: "must remain true"})
		taxSet = false
	}

	var socialLinksJSON []byte
	socialLinksSet := false
	if req.SocialLinks.Set {
		if req.SocialLinks.Null {
			details = append(details, response.Detail{Field: "socialLinks", Issue: "must be a string map"})
		} else {
			links := req.SocialLinks.Value
			if links == nil {
				links = map[string]string{}
			}
			raw, err := json.Marshal(links)
			if err != nil {
				details = append(details, response.Detail{Field: "socialLinks", Issue: "must be a string map"})
			} else {
				socialLinksJSON = raw
				socialLinksSet = true
			}
		}
	}

	if len(details) > 0 {
		return AdminSettings{}, validationError(details...)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetRestaurant(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_lookup", err)
	}
	params := sqlc.UpdateRestaurantSettingsParams{
		ID:                         current.ID,
		Name:                       current.Name,
		Tagline:                    current.Tagline,
		Description:                current.Description,
		Phone:                      current.Phone,
		Email:                      current.Email,
		AddressLine1:               current.AddressLine1,
		AddressLine2:               current.AddressLine2,
		City:                       current.City,
		State:                      current.State,
		PostalCode:                 current.PostalCode,
		Country:                    current.Country,
		Latitude:                   current.Latitude,
		Longitude:                  current.Longitude,
		Timezone:                   current.Timezone,
		DeliveryFeePaise:           current.DeliveryFeePaise,
		FreeDeliveryThresholdPaise: current.FreeDeliveryThresholdPaise,
		MinOrderPaise:              current.MinOrderPaise,
		EstimatedDeliveryMinutes:   current.EstimatedDeliveryMinutes,
		IsAcceptingOrders:          current.IsAcceptingOrders,
		TaxInclusive:               current.TaxInclusive,
		SocialLinks:                current.SocialLinks,
	}
	if name.set {
		params.Name = name.value
	}
	if tagline.set {
		params.Tagline = tagline.value
	}
	if description.set {
		params.Description = description.value
	}
	if phone.set {
		params.Phone = phone.value
	}
	if email.set {
		params.Email = email.value
	}
	if addressLine1.set {
		params.AddressLine1 = addressLine1.value
	}
	if addressLine2.set {
		if addressLine2.null {
			params.AddressLine2 = pgtype.Text{}
		} else {
			params.AddressLine2 = pgtype.Text{String: addressLine2.value, Valid: true}
		}
	}
	if city.set {
		params.City = city.value
	}
	if state.set {
		params.State = state.value
	}
	if postalCode.set {
		params.PostalCode = postalCode.value
	}
	if country.set {
		params.Country = country.value
	}
	if latitude.set {
		if latitude.null {
			params.Latitude = pgtype.Numeric{}
		} else {
			value := latitude.value
			params.Latitude = numericValue(&value)
		}
	}
	if longitude.set {
		if longitude.null {
			params.Longitude = pgtype.Numeric{}
		} else {
			value := longitude.value
			params.Longitude = numericValue(&value)
		}
	}
	if timezone.set {
		params.Timezone = timezone.value
	}
	if deliveryFee.set {
		params.DeliveryFeePaise = deliveryFee.value
	}
	if freeThreshold.set {
		if freeThreshold.null {
			params.FreeDeliveryThresholdPaise = pgtype.Int8{}
		} else {
			params.FreeDeliveryThresholdPaise = pgtype.Int8{Int64: freeThreshold.value, Valid: true}
		}
	}
	if minOrder.set {
		params.MinOrderPaise = minOrder.value
	}
	if estimatedMinutesSet {
		params.EstimatedDeliveryMinutes = int32(estimatedMinutes)
	}
	if acceptingSet {
		params.IsAcceptingOrders = isAcceptingOrders
	}
	if taxSet {
		params.TaxInclusive = taxInclusive
	}
	if socialLinksSet {
		params.SocialLinks = socialLinksJSON
	}

	updated, err := qtx.UpdateRestaurantSettings(ctx, params)
	if err != nil {
		if code, _, ok := pgErrorInfo(err); ok && (code == "23514" || code == "23502" || code == "22P02") {
			return AdminSettings{}, validationError(response.Detail{Field: "body", Issue: "settings violate database constraints"})
		}
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update", err)
	}
	hourRows, err := qtx.ListOpeningHours(ctx, updated.ID)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_hours", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionSettingsUpdate,
		EntityType:  "restaurant",
		EntityID:    updated.ID.String(),
		Metadata:    map[string]any{"catalogVersion": updated.CatalogVersion},
	}); err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_audit", err)
	}
	settings, err := adminSettingsDTO(updated, hourRows)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_map", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_settings_update_commit", err)
	}
	return settings, nil
}

type normalizedOpeningHour struct {
	isClosed bool
	opensAt  pgtype.Time
	closesAt pgtype.Time
}

func parseHHMM(raw string) (pgtype.Time, bool) {
	if !openingTimePattern.MatchString(raw) {
		return pgtype.Time{}, false
	}
	hour := int(raw[0]-'0')*10 + int(raw[1]-'0')
	minute := int(raw[3]-'0')*10 + int(raw[4]-'0')
	micros := int64(hour*60+minute) * 60 * 1_000_000
	return pgtype.Time{Microseconds: micros, Valid: true}, true
}

// UpdateOpeningHours replaces the entire weekly opening-hours schedule
// (D86) and bumps catalog_version so /site/config updates immediately.
func (s *Service) UpdateOpeningHours(ctx context.Context, adminID uuid.UUID, req OpeningHoursUpdateRequest) (AdminSettings, error) {
	var details []response.Detail
	if len(req.Hours) != 7 {
		details = append(details, response.Detail{Field: "hours", Issue: "must contain exactly 7 entries"})
	}
	var normalized [7]normalizedOpeningHour
	var seen [7]bool

	for index, item := range req.Hours {
		prefix := fmt.Sprintf("hours[%d].", index)

		dayValid := false
		day := 0
		if item.DayOfWeek == nil {
			details = append(details, response.Detail{Field: prefix + "dayOfWeek", Issue: "is required"})
		} else if *item.DayOfWeek < 0 || *item.DayOfWeek > 6 {
			details = append(details, response.Detail{Field: prefix + "dayOfWeek", Issue: "must be between 0 and 6"})
		} else {
			day = *item.DayOfWeek
			if seen[day] {
				details = append(details, response.Detail{Field: prefix + "dayOfWeek", Issue: "must be unique"})
			} else {
				seen[day] = true
				dayValid = true
			}
		}

		closedValid := false
		closed := false
		if item.IsClosed == nil {
			details = append(details, response.Detail{Field: prefix + "isClosed", Issue: "is required"})
		} else {
			closed = *item.IsClosed
			closedValid = true
		}
		if !closedValid {
			continue
		}

		if closed {
			timesValid := true
			if item.OpensAt != nil {
				details = append(details, response.Detail{Field: prefix + "opensAt", Issue: "must be null when isClosed is true"})
				timesValid = false
			}
			if item.ClosesAt != nil {
				details = append(details, response.Detail{Field: prefix + "closesAt", Issue: "must be null when isClosed is true"})
				timesValid = false
			}
			if timesValid && dayValid {
				normalized[day] = normalizedOpeningHour{isClosed: true}
			}
			continue
		}

		timesValid := true
		var opensAt, closesAt pgtype.Time
		if item.OpensAt == nil {
			details = append(details, response.Detail{Field: prefix + "opensAt", Issue: "is required when isClosed is false"})
			timesValid = false
		} else if parsed, ok := parseHHMM(*item.OpensAt); !ok {
			details = append(details, response.Detail{Field: prefix + "opensAt", Issue: "must be a HH:MM time"})
			timesValid = false
		} else {
			opensAt = parsed
		}
		if item.ClosesAt == nil {
			details = append(details, response.Detail{Field: prefix + "closesAt", Issue: "is required when isClosed is false"})
			timesValid = false
		} else if parsed, ok := parseHHMM(*item.ClosesAt); !ok {
			details = append(details, response.Detail{Field: prefix + "closesAt", Issue: "must be a HH:MM time"})
			timesValid = false
		} else {
			closesAt = parsed
		}
		if timesValid && opensAt.Microseconds == closesAt.Microseconds {
			details = append(details, response.Detail{Field: prefix + "closesAt", Issue: "must differ from opensAt"})
			timesValid = false
		}
		if timesValid && dayValid {
			normalized[day] = normalizedOpeningHour{isClosed: false, opensAt: opensAt, closesAt: closesAt}
		}
	}
	for day := 0; day < 7; day++ {
		if !seen[day] {
			details = append(details, response.Detail{Field: "hours", Issue: fmt.Sprintf("must include dayOfWeek %d", day)})
		}
	}
	if len(details) > 0 {
		return AdminSettings{}, validationError(details...)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	current, err := qtx.GetRestaurant(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_lookup", err)
	}
	for day := 0; day < 7; day++ {
		entry := normalized[day]
		if err := qtx.UpsertOpeningHour(ctx, sqlc.UpsertOpeningHourParams{
			ID:           newUUID(),
			RestaurantID: current.ID,
			DayOfWeek:    int16(day),
			IsClosed:     entry.isClosed,
			OpensAt:      entry.opensAt,
			ClosesAt:     entry.closesAt,
		}); err != nil {
			if code, _, ok := pgErrorInfo(err); ok && (code == "23514" || code == "23502" || code == "22P02") {
				return AdminSettings{}, validationError(response.Detail{Field: "hours", Issue: "violates opening-hours constraints"})
			}
			return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_upsert", err)
		}
	}
	if err := s.bumpCatalogVersion(ctx, qtx); err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_bump", err)
	}
	updated, err := qtx.GetRestaurant(ctx)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_reload", err)
	}
	hourRows, err := qtx.ListOpeningHours(ctx, updated.ID)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_list", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionOpeningHoursUpdate,
		EntityType:  "restaurant",
		EntityID:    updated.ID.String(),
		Metadata:    map[string]any{"catalogVersion": updated.CatalogVersion},
	}); err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_audit", err)
	}
	settings, err := adminSettingsDTO(updated, hourRows)
	if err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_map", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AdminSettings{}, s.internalError(ctx, "admin_opening_hours_commit", err)
	}
	return settings, nil
}
