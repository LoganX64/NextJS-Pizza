package contact

import (
	"bytes"
	"encoding/json"
	"time"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// ContactMessage is the admin-facing contact message DTO (OpenAPI
// ContactMessage schema).
type ContactMessage struct {
	ID        string  `json:"id"`
	UserID    *string `json:"userId"`
	Name      string  `json:"name"`
	Email     string  `json:"email"`
	Subject   string  `json:"subject"`
	Message   string  `json:"message"`
	Status    string  `json:"status"`
	AdminNote *string `json:"adminNote"`
	RepliedAt *string `json:"repliedAt"`
	CreatedAt string  `json:"createdAt"`
	UpdatedAt string  `json:"updatedAt"`
}

// ContactCreateResponse is the payload of POST /api/v1/contact.
type ContactCreateResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// ContactCreateRequest is the public contact submission body.
type ContactCreateRequest struct {
	Name    string `json:"name"`
	Email   string `json:"email"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// ContactReplyRequest is the admin reply body.
type ContactReplyRequest struct {
	Message string `json:"message"`
}

// optionalField distinguishes an omitted JSON field from an explicit null or
// value in partial update bodies.
type optionalField[T any] struct {
	Set   bool
	Null  bool
	Value T
}

// UnmarshalJSON records presence and nullability before decoding the value.
func (o *optionalField[T]) UnmarshalJSON(data []byte) error {
	o.Set = true
	trimmed := bytes.TrimSpace(data)
	if bytes.Equal(trimmed, []byte("null")) {
		o.Null = true
		var zero T
		o.Value = zero
		return nil
	}
	var value T
	if err := json.Unmarshal(trimmed, &value); err != nil {
		return err
	}
	o.Value = value
	return nil
}

// ContactMessageUpdateRequest is the triage update body. Status and adminNote
// are optional; adminNote accepts a string or null to clear.
type ContactMessageUpdateRequest struct {
	Status    optionalField[string] `json:"status"`
	AdminNote optionalField[string] `json:"adminNote"`
}

// ContactFilters are the validated inbox filters for GET
// /admin/contact-messages.
type ContactFilters struct {
	Status string
	Q      string
	Page   int
	Limit  int
}

// PageMeta is the pagination metadata envelope.
type PageMeta struct {
	Page       int   `json:"page"`
	Limit      int   `json:"limit"`
	Total      int64 `json:"total"`
	TotalPages int   `json:"totalPages"`
}

func messageFromRow(row sqlc.ContactMessage) ContactMessage {
	var userID *string
	if row.UserID.Valid {
		value := row.UserID.UUID.String()
		userID = &value
	}
	var adminNote *string
	if row.AdminNote.Valid {
		value := row.AdminNote.String
		adminNote = &value
	}
	var repliedAt *string
	if row.RepliedAt.Valid {
		value := row.RepliedAt.Time.UTC().Format(time.RFC3339)
		repliedAt = &value
	}
	return ContactMessage{
		ID:        row.ID.String(),
		UserID:    userID,
		Name:      row.Name,
		Email:     row.Email,
		Subject:   row.Subject,
		Message:   row.Message,
		Status:    row.Status,
		AdminNote: adminNote,
		RepliedAt: repliedAt,
		CreatedAt: row.CreatedAt.Time.UTC().Format(time.RFC3339),
		UpdatedAt: row.UpdatedAt.Time.UTC().Format(time.RFC3339),
	}
}
