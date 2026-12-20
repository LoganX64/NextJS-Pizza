// Package address implements the customer address book: CRUD over delivery
// addresses, the 5-address cap, default-address invariants and the Delhi-only
// serviceability rule.
package address

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/big"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/config"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const maxActiveAddresses = 5

// AddressDTO is the public representation of a delivery address.
type AddressDTO struct {
	ID            string   `json:"id"`
	Label         *string  `json:"label"`
	RecipientName string   `json:"recipientName"`
	Phone         string   `json:"phone"`
	Line1         string   `json:"line1"`
	Line2         *string  `json:"line2"`
	City          string   `json:"city"`
	State         string   `json:"state"`
	PostalCode    string   `json:"postalCode"`
	Country       string   `json:"country"`
	Latitude      *float64 `json:"latitude"`
	Longitude     *float64 `json:"longitude"`
	IsDefault     bool     `json:"isDefault"`
	CreatedAt     string   `json:"createdAt"`
	UpdatedAt     string   `json:"updatedAt"`
}

// Service implements the address book business logic.
type Service struct {
	logger *slog.Logger
	pool   *pgxpool.Pool
	q      *sqlc.Queries
}

// NewService wires the address service. A nil logger falls back to
// slog.Default; a nil pool is an error. Configuration is accepted for symmetry
// with the other services and may be nil.
func NewService(_ *config.Config, logger *slog.Logger, pool *pgxpool.Pool) (*Service, error) {
	if pool == nil {
		return nil, errors.New("address: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		logger: logger,
		pool:   pool,
		q:      sqlc.New(pool),
	}, nil
}

// List returns the user's active addresses, default first.
func (s *Service) List(ctx context.Context, userID uuid.UUID) ([]AddressDTO, error) {
	rows, err := s.q.ListAddressesByUser(ctx, userID)
	if err != nil {
		return nil, s.internalError(ctx, "list_addresses", err)
	}
	dtos := make([]AddressDTO, 0, len(rows))
	for _, row := range rows {
		dtos = append(dtos, addressDTOFromRow(row))
	}
	return dtos, nil
}

// Create validates and inserts a new address. The first active address is
// always the default, and at most 5 active addresses are allowed.
func (s *Service) Create(ctx context.Context, userID uuid.UUID, in AddressInput) (AddressDTO, error) {
	fields, err := validateFields(buildCreateFields(in))
	if err != nil {
		return AddressDTO{}, err
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AddressDTO{}, s.internalError(ctx, "create_address_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return AddressDTO{}, err
	}

	count, err := qtx.CountActiveAddressesByUser(ctx, userID)
	if err != nil {
		return AddressDTO{}, s.internalError(ctx, "create_address_count", err)
	}
	if count >= maxActiveAddresses {
		return AddressDTO{}, maxAddressesError()
	}

	isDefault := fields.isDefault || count == 0
	if isDefault && count > 0 {
		if err := qtx.UnsetDefaultAddresses(ctx, userID); err != nil {
			return AddressDTO{}, s.internalError(ctx, "create_address_unset_default", err)
		}
	}

	row, err := qtx.CreateAddress(ctx, sqlc.CreateAddressParams{
		ID:            newUUID(),
		UserID:        userID,
		Label:         textValue(fields.label),
		RecipientName: fields.recipientName,
		Phone:         fields.phone,
		Line1:         fields.line1,
		Line2:         textValue(fields.line2),
		City:          fields.city,
		State:         fields.state,
		PostalCode:    fields.postalCode,
		Country:       fields.country,
		Latitude:      numericValue(fields.latitude),
		Longitude:     numericValue(fields.longitude),
		IsDefault:     isDefault,
	})
	if err != nil {
		return AddressDTO{}, s.internalError(ctx, "create_address_insert", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AddressDTO{}, s.internalError(ctx, "create_address_commit", err)
	}
	return addressDTOFromRow(row), nil
}

// Get returns one active address owned by the user.
func (s *Service) Get(ctx context.Context, userID, addressID uuid.UUID) (AddressDTO, error) {
	row, err := s.q.GetAddressByIDForUser(ctx, sqlc.GetAddressByIDForUserParams{
		ID:     addressID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AddressDTO{}, addressNotFoundError()
		}
		return AddressDTO{}, s.internalError(ctx, "get_address", err)
	}
	return addressDTOFromRow(row), nil
}

// Update merges a partial update over the stored address, re-validates the
// result and maintains the single-default invariant. Clearing isDefault on the
// default address promotes the oldest other active address; if it is the only
// active address it stays the default.
func (s *Service) Update(ctx context.Context, userID, addressID uuid.UUID, patch AddressUpdateRequest) (AddressDTO, error) {
	if !patch.provided() {
		return AddressDTO{}, fieldValidationError("body", "at least one field is required")
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AddressDTO{}, s.internalError(ctx, "update_address_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return AddressDTO{}, err
	}

	current, err := qtx.GetAddressByIDForUser(ctx, sqlc.GetAddressByIDForUserParams{
		ID:     addressID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AddressDTO{}, addressNotFoundError()
		}
		return AddressDTO{}, s.internalError(ctx, "update_address_lookup", err)
	}

	merged := fieldsFromRow(current)
	if err := applyPatch(&merged, patch); err != nil {
		return AddressDTO{}, err
	}
	merged, err = validateFields(merged)
	if err != nil {
		return AddressDTO{}, err
	}

	wasDefault := current.IsDefault
	isDefault := merged.isDefault
	switch {
	case isDefault && !wasDefault:
		if err := qtx.UnsetDefaultAddresses(ctx, userID); err != nil {
			return AddressDTO{}, s.internalError(ctx, "update_address_unset_default", err)
		}
	case !isDefault && wasDefault:
		rows, listErr := qtx.ListAddressesByUser(ctx, userID)
		if listErr != nil {
			return AddressDTO{}, s.internalError(ctx, "update_address_list", listErr)
		}
		next := oldestOtherAddress(rows, current.ID)
		if next == nil {
			// The target is the only active address; it must stay default.
			isDefault = true
		} else {
			if err := qtx.UnsetDefaultAddresses(ctx, userID); err != nil {
				return AddressDTO{}, s.internalError(ctx, "update_address_unset_default", err)
			}
			if _, err := qtx.SetAddressDefault(ctx, sqlc.SetAddressDefaultParams{
				ID:     next.ID,
				UserID: userID,
			}); err != nil {
				return AddressDTO{}, s.internalError(ctx, "update_address_promote_default", err)
			}
		}
	}

	row, err := qtx.UpdateAddress(ctx, sqlc.UpdateAddressParams{
		ID:            addressID,
		UserID:        userID,
		Label:         textValue(merged.label),
		RecipientName: merged.recipientName,
		Phone:         merged.phone,
		Line1:         merged.line1,
		Line2:         textValue(merged.line2),
		City:          merged.city,
		State:         merged.state,
		PostalCode:    merged.postalCode,
		Country:       merged.country,
		Latitude:      numericValue(merged.latitude),
		Longitude:     numericValue(merged.longitude),
		IsDefault:     isDefault,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AddressDTO{}, addressNotFoundError()
		}
		return AddressDTO{}, s.internalError(ctx, "update_address_save", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AddressDTO{}, s.internalError(ctx, "update_address_commit", err)
	}
	return addressDTOFromRow(row), nil
}

// Delete soft-deletes an address. When the deleted address was the default,
// the oldest remaining active address is promoted (if any).
func (s *Service) Delete(ctx context.Context, userID, addressID uuid.UUID) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return s.internalError(ctx, "delete_address_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return err
	}

	current, err := qtx.GetAddressByIDForUser(ctx, sqlc.GetAddressByIDForUserParams{
		ID:     addressID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return addressNotFoundError()
		}
		return s.internalError(ctx, "delete_address_lookup", err)
	}

	deleted, err := qtx.SoftDeleteAddress(ctx, sqlc.SoftDeleteAddressParams{
		ID:     addressID,
		UserID: userID,
	})
	if err != nil {
		return s.internalError(ctx, "delete_address_soft_delete", err)
	}
	if deleted != 1 {
		return addressNotFoundError()
	}
	if current.IsDefault {
		if _, err := qtx.PromoteOldestAddressAsDefault(ctx, userID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return s.internalError(ctx, "delete_address_promote_default", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return s.internalError(ctx, "delete_address_commit", err)
	}
	return nil
}

// SetDefault marks one owned active address as the sole default.
func (s *Service) SetDefault(ctx context.Context, userID, addressID uuid.UUID) (AddressDTO, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return AddressDTO{}, s.internalError(ctx, "set_default_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	if err := s.lockUser(ctx, qtx, userID); err != nil {
		return AddressDTO{}, err
	}

	if _, err := qtx.GetAddressByIDForUser(ctx, sqlc.GetAddressByIDForUserParams{
		ID:     addressID,
		UserID: userID,
	}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AddressDTO{}, addressNotFoundError()
		}
		return AddressDTO{}, s.internalError(ctx, "set_default_lookup", err)
	}

	if err := qtx.UnsetDefaultAddresses(ctx, userID); err != nil {
		return AddressDTO{}, s.internalError(ctx, "set_default_unset", err)
	}
	row, err := qtx.SetAddressDefault(ctx, sqlc.SetAddressDefaultParams{
		ID:     addressID,
		UserID: userID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AddressDTO{}, addressNotFoundError()
		}
		return AddressDTO{}, s.internalError(ctx, "set_default_save", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return AddressDTO{}, s.internalError(ctx, "set_default_commit", err)
	}
	return addressDTOFromRow(row), nil
}

// lockUser serializes all address mutations for a user by taking a row lock on
// the user. A concurrently deleted user maps to 401.
func (s *Service) lockUser(ctx context.Context, q *sqlc.Queries, userID uuid.UUID) error {
	if _, err := q.LockUserByID(ctx, userID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return unauthenticatedError("authentication required")
		}
		return s.internalError(ctx, "lock_user", err)
	}
	return nil
}

// internalError logs only the operation scope and error type and returns the
// generic 500 envelope. PII never reaches the logs.
func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "address operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "address operation failed", "scope", scope)
	}
	return &HTTPError{Status: 500, Code: response.CodeInternalError, Message: "internal server error"}
}

// oldestOtherAddress returns the active address other than exclude with the
// earliest created_at (id as tie-break), or nil when none exists.
func oldestOtherAddress(rows []sqlc.Address, exclude uuid.UUID) *sqlc.Address {
	var oldest *sqlc.Address
	for i := range rows {
		if rows[i].ID == exclude {
			continue
		}
		if oldest == nil || addressBefore(rows[i], *oldest) {
			oldest = &rows[i]
		}
	}
	return oldest
}

func addressBefore(a, b sqlc.Address) bool {
	if !a.CreatedAt.Time.Equal(b.CreatedAt.Time) {
		return a.CreatedAt.Time.Before(b.CreatedAt.Time)
	}
	return a.ID.String() < b.ID.String()
}

// --- Mapping helpers ---------------------------------------------------------

func addressDTOFromRow(a sqlc.Address) AddressDTO {
	return AddressDTO{
		ID:            a.ID.String(),
		Label:         textPointer(a.Label),
		RecipientName: a.RecipientName,
		Phone:         a.Phone,
		Line1:         a.Line1,
		Line2:         textPointer(a.Line2),
		City:          a.City,
		State:         a.State,
		PostalCode:    a.PostalCode,
		Country:       a.Country,
		Latitude:      numericPointer(a.Latitude),
		Longitude:     numericPointer(a.Longitude),
		IsDefault:     a.IsDefault,
		CreatedAt:     formatTime(a.CreatedAt.Time),
		UpdatedAt:     formatTime(a.UpdatedAt.Time),
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func textPointer(v pgtype.Text) *string {
	if !v.Valid {
		return nil
	}
	s := v.String
	return &s
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

// numericPointer converts a NUMERIC value to a *float64 exactly using big.Rat:
// value = Int * 10^Exp.
func numericPointer(n pgtype.Numeric) *float64 {
	if !n.Valid || n.Int == nil {
		return nil
	}
	rat := new(big.Rat).SetInt(n.Int)
	if n.Exp != 0 {
		exp := int64(n.Exp)
		if exp < 0 {
			exp = -exp
		}
		scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(exp), nil)
		if n.Exp > 0 {
			rat.Mul(rat, new(big.Rat).SetInt(scale))
		} else {
			rat.Quo(rat, new(big.Rat).SetInt(scale))
		}
	}
	f, _ := rat.Float64()
	return &f
}

// numericValue stores a float as NUMERIC(9,6) with 6-decimal precision.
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

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}
