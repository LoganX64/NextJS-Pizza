package address

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	maxRecipientNameLength = 120
	defaultCountry         = "IN"
)

var postalCodePattern = regexp.MustCompile(`^[0-9]{6}$`)

// AddressInput is the payload for creating a delivery address.
type AddressInput struct {
	Label         *string  `json:"label"`
	RecipientName string   `json:"recipientName"`
	Phone         string   `json:"phone"`
	Line1         string   `json:"line1"`
	Line2         *string  `json:"line2"`
	City          string   `json:"city"`
	State         string   `json:"state"`
	PostalCode    string   `json:"postalCode"`
	Country       *string  `json:"country"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	IsDefault     bool     `json:"isDefault"`
}

// AddressUpdateRequest is a partial address update. Each field is kept raw so
// an absent field (len == 0) can be distinguished from an explicit null.
type AddressUpdateRequest struct {
	Label         json.RawMessage `json:"label"`
	RecipientName json.RawMessage `json:"recipientName"`
	Phone         json.RawMessage `json:"phone"`
	Line1         json.RawMessage `json:"line1"`
	Line2         json.RawMessage `json:"line2"`
	City          json.RawMessage `json:"city"`
	State         json.RawMessage `json:"state"`
	PostalCode    json.RawMessage `json:"postalCode"`
	Country       json.RawMessage `json:"country"`
	Latitude      json.RawMessage `json:"latitude"`
	Longitude     json.RawMessage `json:"longitude"`
	IsDefault     json.RawMessage `json:"isDefault"`
}

// provided reports whether the patch contains at least one field.
func (p AddressUpdateRequest) provided() bool {
	return len(p.Label) > 0 ||
		len(p.RecipientName) > 0 ||
		len(p.Phone) > 0 ||
		len(p.Line1) > 0 ||
		len(p.Line2) > 0 ||
		len(p.City) > 0 ||
		len(p.State) > 0 ||
		len(p.PostalCode) > 0 ||
		len(p.Country) > 0 ||
		len(p.Latitude) > 0 ||
		len(p.Longitude) > 0 ||
		len(p.IsDefault) > 0
}

// addressFields is the mutable working set for create/update validation.
type addressFields struct {
	label         *string
	recipientName string
	phone         string
	line1         string
	line2         *string
	city          string
	state         string
	postalCode    string
	country       string
	latitude      *float64
	longitude     *float64
	isDefault     bool
}

func buildCreateFields(in AddressInput) addressFields {
	country := defaultCountry
	if in.Country != nil {
		country = *in.Country
	}
	return addressFields{
		label:         in.Label,
		recipientName: in.RecipientName,
		phone:         in.Phone,
		line1:         in.Line1,
		line2:         in.Line2,
		city:          in.City,
		state:         in.State,
		postalCode:    in.PostalCode,
		country:       country,
		latitude:      in.Latitude,
		longitude:     in.Longitude,
		isDefault:     in.IsDefault,
	}
}

func fieldsFromRow(row sqlc.Address) addressFields {
	return addressFields{
		label:         textPointer(row.Label),
		recipientName: row.RecipientName,
		phone:         row.Phone,
		line1:         row.Line1,
		line2:         textPointer(row.Line2),
		city:          row.City,
		state:         row.State,
		postalCode:    row.PostalCode,
		country:       row.Country,
		latitude:      numericPointer(row.Latitude),
		longitude:     numericPointer(row.Longitude),
		isDefault:     row.IsDefault,
	}
}

func rawIsNull(raw json.RawMessage) bool {
	return string(bytes.TrimSpace(raw)) == "null"
}

func assignNullableString(dst **string, raw json.RawMessage, field string) error {
	if rawIsNull(raw) {
		*dst = nil
		return nil
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return fieldValidationError(field, "must be a string or null")
	}
	*dst = &v
	return nil
}

func assignRequiredString(dst *string, raw json.RawMessage, field string) error {
	if rawIsNull(raw) {
		return fieldValidationError(field, "must not be null")
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return fieldValidationError(field, "must be a string")
	}
	*dst = v
	return nil
}

func assignNullableFloat(dst **float64, raw json.RawMessage, field string) error {
	if rawIsNull(raw) {
		*dst = nil
		return nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return fieldValidationError(field, "must be a number or null")
	}
	*dst = &v
	return nil
}

func assignRequiredBool(dst *bool, raw json.RawMessage, field string) error {
	if rawIsNull(raw) {
		return fieldValidationError(field, "must not be null")
	}
	var v bool
	if err := json.Unmarshal(raw, &v); err != nil {
		return fieldValidationError(field, "must be a boolean")
	}
	*dst = v
	return nil
}

// applyPatch merges a partial update over the stored address fields. Explicit
// null is accepted only for nullable fields; other fields reject it.
func applyPatch(f *addressFields, p AddressUpdateRequest) error {
	if len(p.Label) > 0 {
		if err := assignNullableString(&f.label, p.Label, "label"); err != nil {
			return err
		}
	}
	if len(p.RecipientName) > 0 {
		if err := assignRequiredString(&f.recipientName, p.RecipientName, "recipientName"); err != nil {
			return err
		}
	}
	if len(p.Phone) > 0 {
		if err := assignRequiredString(&f.phone, p.Phone, "phone"); err != nil {
			return err
		}
	}
	if len(p.Line1) > 0 {
		if err := assignRequiredString(&f.line1, p.Line1, "line1"); err != nil {
			return err
		}
	}
	if len(p.Line2) > 0 {
		if err := assignNullableString(&f.line2, p.Line2, "line2"); err != nil {
			return err
		}
	}
	if len(p.City) > 0 {
		if err := assignRequiredString(&f.city, p.City, "city"); err != nil {
			return err
		}
	}
	if len(p.State) > 0 {
		if err := assignRequiredString(&f.state, p.State, "state"); err != nil {
			return err
		}
	}
	if len(p.PostalCode) > 0 {
		if err := assignRequiredString(&f.postalCode, p.PostalCode, "postalCode"); err != nil {
			return err
		}
	}
	if len(p.Country) > 0 {
		if err := assignRequiredString(&f.country, p.Country, "country"); err != nil {
			return err
		}
	}
	if len(p.Latitude) > 0 {
		if err := assignNullableFloat(&f.latitude, p.Latitude, "latitude"); err != nil {
			return err
		}
	}
	if len(p.Longitude) > 0 {
		if err := assignNullableFloat(&f.longitude, p.Longitude, "longitude"); err != nil {
			return err
		}
	}
	if len(p.IsDefault) > 0 {
		if err := assignRequiredBool(&f.isDefault, p.IsDefault, "isDefault"); err != nil {
			return err
		}
	}
	return nil
}

func trimToNil(v *string) *string {
	if v == nil {
		return nil
	}
	s := strings.TrimSpace(*v)
	if s == "" {
		return nil
	}
	return &s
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

func notServiceableError(f addressFields) *HTTPError {
	var details []response.Detail
	if !isDelhiState(f.state) {
		details = append(details, response.Detail{Field: "state", Issue: "must be Delhi or New Delhi"})
	}
	if !strings.HasPrefix(f.postalCode, "110") {
		details = append(details, response.Detail{Field: "postalCode", Issue: "must start with 110"})
	}
	return &HTTPError{
		Status:  422,
		Code:    response.CodeDeliveryNotServiceable,
		Message: "delivery is only available within Delhi",
		Details: details,
	}
}

// validateFields trims, validates and normalizes the merged address fields.
// Field-level failures return 400 first; the Delhi serviceability rule is only
// evaluated once all field validations pass and returns 422 when it fails.
func validateFields(f addressFields) (addressFields, error) {
	var details []response.Detail

	name := strings.TrimSpace(f.recipientName)
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "recipientName", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxRecipientNameLength:
		details = append(details, response.Detail{Field: "recipientName", Issue: "must be at most 120 characters"})
	}
	f.recipientName = name

	phone, err := auth.NormalizePhone(f.phone)
	if err != nil {
		details = append(details, response.Detail{Field: "phone", Issue: err.Error()})
	} else if phone == "" {
		details = append(details, response.Detail{Field: "phone", Issue: "is required"})
	}
	f.phone = phone

	line1 := strings.TrimSpace(f.line1)
	if line1 == "" {
		details = append(details, response.Detail{Field: "line1", Issue: "is required"})
	}
	f.line1 = line1

	f.line2 = trimToNil(f.line2)
	f.label = trimToNil(f.label)

	city := strings.TrimSpace(f.city)
	if city == "" {
		details = append(details, response.Detail{Field: "city", Issue: "is required"})
	}
	f.city = city

	state := strings.TrimSpace(f.state)
	if state == "" {
		details = append(details, response.Detail{Field: "state", Issue: "is required"})
	}
	f.state = state

	postalCode := strings.TrimSpace(f.postalCode)
	if !postalCodePattern.MatchString(postalCode) {
		details = append(details, response.Detail{Field: "postalCode", Issue: "must be exactly 6 digits"})
	}
	f.postalCode = postalCode

	country := strings.TrimSpace(f.country)
	if country == "" {
		details = append(details, response.Detail{Field: "country", Issue: "is required"})
	}
	f.country = country

	if f.latitude != nil {
		if !isFinite(*f.latitude) || *f.latitude < -90 || *f.latitude > 90 {
			details = append(details, response.Detail{Field: "latitude", Issue: "must be between -90 and 90"})
		}
	}
	if f.longitude != nil {
		if !isFinite(*f.longitude) || *f.longitude < -180 || *f.longitude > 180 {
			details = append(details, response.Detail{Field: "longitude", Issue: "must be between -180 and 180"})
		}
	}

	if len(details) > 0 {
		return f, validationError(details...)
	}
	if !isServiceable(f.state, f.postalCode) {
		return f, notServiceableError(f)
	}
	return f, nil
}
