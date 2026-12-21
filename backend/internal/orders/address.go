package orders

import (
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/address"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	maxRecipientNameLength       = 120
	maxSpecialInstructionsLength = 500
	maxCancellationReasonLength  = 500
	maxIdempotencyKeyLength      = 255
	defaultCountry               = "IN"
)

var postalCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

// normalizeInlineAddress validates and normalizes an inline checkout delivery
// address using the same rules as the stored address book: field validation
// issues aggregate into a 400 VALIDATION_ERROR first, then the Delhi-only
// serviceability rule returns 422 DELIVERY_AREA_NOT_SERVICEABLE. The returned
// snapshot is the frozen address stored on the order.
func normalizeInlineAddress(in address.AddressInput) (AddressSnapshot, *HTTPError) {
	var details []response.Detail

	name := strings.TrimSpace(in.RecipientName)
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "recipientName", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxRecipientNameLength:
		details = append(details, response.Detail{Field: "recipientName", Issue: "must be at most 120 characters"})
	}

	phone, err := auth.NormalizePhone(in.Phone)
	if err != nil {
		details = append(details, response.Detail{Field: "phone", Issue: err.Error()})
	} else if phone == "" {
		details = append(details, response.Detail{Field: "phone", Issue: "is required"})
	}

	line1 := strings.TrimSpace(in.Line1)
	if line1 == "" {
		details = append(details, response.Detail{Field: "line1", Issue: "is required"})
	}

	line2 := trimStringPointer(in.Line2)

	city := strings.TrimSpace(in.City)
	if city == "" {
		details = append(details, response.Detail{Field: "city", Issue: "is required"})
	}

	state := strings.TrimSpace(in.State)
	if state == "" {
		details = append(details, response.Detail{Field: "state", Issue: "is required"})
	}

	postalCode := strings.TrimSpace(in.PostalCode)
	if !postalCodePattern.MatchString(postalCode) {
		details = append(details, response.Detail{Field: "postalCode", Issue: "must be exactly 6 digits"})
	}

	country := defaultCountry
	if in.Country != nil {
		country = strings.TrimSpace(*in.Country)
	}
	if country == "" {
		details = append(details, response.Detail{Field: "country", Issue: "is required"})
	}

	if in.Latitude != nil {
		if !isFinite(*in.Latitude) || *in.Latitude < -90 || *in.Latitude > 90 {
			details = append(details, response.Detail{Field: "latitude", Issue: "must be between -90 and 90"})
		}
	}
	if in.Longitude != nil {
		if !isFinite(*in.Longitude) || *in.Longitude < -180 || *in.Longitude > 180 {
			details = append(details, response.Detail{Field: "longitude", Issue: "must be between -180 and 180"})
		}
	}

	if len(details) > 0 {
		return AddressSnapshot{}, validationError(details...)
	}
	if !isServiceable(state, postalCode) {
		return AddressSnapshot{}, notServiceableError(state, postalCode)
	}
	return AddressSnapshot{
		RecipientName: name,
		Phone:         phone,
		Line1:         line1,
		Line2:         line2,
		City:          city,
		State:         state,
		PostalCode:    postalCode,
		Country:       country,
	}, nil
}

// addressSnapshotFromRow freezes a stored address row into the order snapshot
// shape. The snapshot stores only the delivery-relevant fields, never the label,
// coordinates or default flag.
func addressSnapshotFromRow(row sqlc.Address) AddressSnapshot {
	return AddressSnapshot{
		RecipientName: row.RecipientName,
		Phone:         row.Phone,
		Line1:         row.Line1,
		Line2:         textPointer(row.Line2),
		City:          row.City,
		State:         row.State,
		PostalCode:    row.PostalCode,
		Country:       row.Country,
	}
}

func trimStringPointer(v *string) *string {
	if v == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*v)
	if trimmed == "" {
		return nil
	}
	return &trimmed
}

func isFinite(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func isDelhiState(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "delhi", "new delhi":
		return true
	default:
		return false
	}
}

func isServiceable(state, postalCode string) bool {
	return isDelhiState(state) && strings.HasPrefix(postalCode, "110")
}

func notServiceableError(state, postalCode string) *HTTPError {
	var details []response.Detail
	if !isDelhiState(state) {
		details = append(details, response.Detail{Field: "state", Issue: "must be Delhi or New Delhi"})
	}
	if !strings.HasPrefix(postalCode, "110") {
		details = append(details, response.Detail{Field: "postalCode", Issue: "must start with 110"})
	}
	return &HTTPError{
		Status:  422,
		Code:    response.CodeDeliveryNotServiceable,
		Message: "delivery is only available within Delhi",
		Details: details,
	}
}
