package contact

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/audit"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/auth"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/notify"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

const (
	maxNameLen       = 120
	maxMessageLen    = 5000
	maxSearchLen     = 120
	defaultListLimit = 20
	maxListLimit     = 100
	maxPostgresOff   = int64(1<<31 - 1)
)

var subjectWhitelist = []string{
	"General enquiry",
	"Order support",
	"Catering & events",
	"Feedback",
	"Partnership",
}

const subjectIssue = "must be one of General enquiry, Order support, Catering & events, Feedback, Partnership"
const statusIssue = "must be one of new, read, replied, closed"

// Service implements contact submission, admin inbox triage and best-effort
// acknowledgement/reply email enqueueing.
type Service struct {
	logger   *slog.Logger
	pool     *pgxpool.Pool
	q        *sqlc.Queries
	notifier notify.Notifier
}

// NewService wires the contact service. A nil logger falls back to
// slog.Default; a nil database pool is an error.
func NewService(logger *slog.Logger, pool *pgxpool.Pool, notifier notify.Notifier) (*Service, error) {
	if pool == nil {
		return nil, errors.New("contact: database pool is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{
		logger:   logger,
		pool:     pool,
		q:        sqlc.New(pool),
		notifier: notifier,
	}, nil
}

// Submit validates and stores a public contact message, then enqueues a
// best-effort acknowledgement email after commit.
func (s *Service) Submit(ctx context.Context, req ContactCreateRequest, ip *netip.Addr) (ContactCreateResponse, error) {
	name := strings.TrimSpace(req.Name)
	email := auth.NormalizeEmail(req.Email)
	subjectRaw := strings.TrimSpace(req.Subject)
	message := strings.TrimSpace(req.Message)

	var details []response.Detail
	switch {
	case name == "":
		details = append(details, response.Detail{Field: "name", Issue: "is required"})
	case utf8.RuneCountInString(name) > maxNameLen:
		details = append(details, response.Detail{Field: "name", Issue: "must be at most 120 characters"})
	}
	switch {
	case email == "":
		details = append(details, response.Detail{Field: "email", Issue: "is required"})
	case auth.ValidateEmail(email) != nil:
		details = append(details, response.Detail{Field: "email", Issue: "must be a valid email address"})
	}
	canonicalSubject := ""
	switch subjectRaw {
	case "":
		details = append(details, response.Detail{Field: "subject", Issue: "is required"})
	default:
		if matched, ok := canonicalSubjectFor(subjectRaw); ok {
			canonicalSubject = matched
		} else {
			details = append(details, response.Detail{Field: "subject", Issue: subjectIssue})
		}
	}
	switch {
	case message == "":
		details = append(details, response.Detail{Field: "message", Issue: "is required"})
	case utf8.RuneCountInString(message) > maxMessageLen:
		details = append(details, response.Detail{Field: "message", Issue: "must be at most 5000 characters"})
	}
	if len(details) > 0 {
		return ContactCreateResponse{}, validationError(details...)
	}

	row, err := s.q.CreateContactMessage(ctx, sqlc.CreateContactMessageParams{
		ID:      newUUID(),
		UserID:  uuid.NullUUID{},
		Name:    name,
		Email:   email,
		Subject: canonicalSubject,
		Message: message,
		Status:  "new",
		Ip:      ip,
	})
	if err != nil {
		return ContactCreateResponse{}, s.internalError(ctx, "submit_create", err)
	}

	s.sendContactAck(ctx, row)
	return ContactCreateResponse{ID: row.ID.String(), Status: row.Status}, nil
}

// List returns one page of admin contact messages newest first.
func (s *Service) List(ctx context.Context, filters ContactFilters) ([]ContactMessage, PageMeta, error) {
	normalized, err := validateFilters(filters)
	if err != nil {
		return nil, PageMeta{}, err
	}
	params := sqlc.ListContactMessagesFilteredParams{
		Status: textValue(normalized.status),
		Q:      textValue(normalized.q),
		Limit:  int32(normalized.Limit),
		Offset: pageOffset(normalized.Page, normalized.Limit),
	}
	rows, err := s.q.ListContactMessagesFiltered(ctx, params)
	if err != nil {
		return nil, PageMeta{}, s.internalError(ctx, "list_contact_messages", err)
	}
	total, err := s.q.CountContactMessagesFiltered(ctx, sqlc.CountContactMessagesFilteredParams{
		Status: params.Status,
		Q:      params.Q,
	})
	if err != nil {
		return nil, PageMeta{}, s.internalError(ctx, "count_contact_messages", err)
	}
	items := make([]ContactMessage, 0, len(rows))
	for _, row := range rows {
		items = append(items, messageFromRow(row))
	}
	totalPages := 0
	if total > 0 {
		totalPages = int((total + int64(normalized.Limit) - 1) / int64(normalized.Limit))
	}
	return items, PageMeta{
		Page:       normalized.Page,
		Limit:      normalized.Limit,
		Total:      total,
		TotalPages: totalPages,
	}, nil
}

// Get returns one contact message by id. Malformed and unknown ids return 404.
func (s *Service) Get(ctx context.Context, idStr string) (ContactMessage, error) {
	id, ok := parseMessageID(idStr)
	if !ok {
		return ContactMessage{}, contactNotFoundError()
	}
	row, err := s.q.GetContactMessageByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContactMessage{}, contactNotFoundError()
		}
		return ContactMessage{}, s.internalError(ctx, "get_contact_message", err)
	}
	return messageFromRow(row), nil
}

// Update applies a free triage status change and/or adminNote update and
// writes an audit row in the same transaction (D70).
func (s *Service) Update(ctx context.Context, adminID uuid.UUID, idStr string, req ContactMessageUpdateRequest) (ContactMessage, error) {
	var details []response.Detail
	statusSet := req.Status.Set
	newStatus := ""
	if statusSet {
		if req.Status.Null || !isValidStatus(strings.TrimSpace(req.Status.Value)) {
			details = append(details, response.Detail{Field: "status", Issue: statusIssue})
		} else {
			newStatus = strings.TrimSpace(req.Status.Value)
		}
	}
	if len(details) > 0 {
		return ContactMessage{}, validationError(details...)
	}
	id, ok := parseMessageID(idStr)
	if !ok {
		return ContactMessage{}, contactNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContactMessage{}, s.internalError(ctx, "update_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	existing, err := qtx.GetContactMessageByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContactMessage{}, contactNotFoundError()
		}
		return ContactMessage{}, s.internalError(ctx, "update_lookup", err)
	}
	effectiveStatus := existing.Status
	if statusSet {
		effectiveStatus = newStatus
	}
	effectiveNote := existing.AdminNote
	if req.AdminNote.Set {
		if req.AdminNote.Null {
			effectiveNote = pgtype.Text{}
		} else {
			trimmed := strings.TrimSpace(req.AdminNote.Value)
			if trimmed == "" {
				effectiveNote = pgtype.Text{}
			} else {
				effectiveNote = pgtype.Text{String: trimmed, Valid: true}
			}
		}
	}
	updated, err := qtx.UpdateContactMessageTriage(ctx, sqlc.UpdateContactMessageTriageParams{
		ID:        id,
		Status:    effectiveStatus,
		AdminNote: effectiveNote,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContactMessage{}, contactNotFoundError()
		}
		return ContactMessage{}, s.internalError(ctx, "update_triage", err)
	}
	metadata := map[string]any{
		"from": existing.Status,
		"to":   effectiveStatus,
	}
	if req.AdminNote.Set {
		if effectiveNote.Valid {
			metadata["adminNote"] = effectiveNote.String
		} else {
			metadata["adminNote"] = nil
		}
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionContactStatusUpdate,
		EntityType:  "contact_message",
		EntityID:    id.String(),
		Metadata:    metadata,
	}); err != nil {
		return ContactMessage{}, s.internalError(ctx, "update_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ContactMessage{}, s.internalError(ctx, "update_commit", err)
	}
	return messageFromRow(updated), nil
}

// Reply records an admin reply, sets replied metadata and audits the change in
// one transaction, then enqueues the reply email best-effort after commit.
func (s *Service) Reply(ctx context.Context, adminID uuid.UUID, idStr string, req ContactReplyRequest) (ContactMessage, error) {
	message := strings.TrimSpace(req.Message)
	switch {
	case message == "":
		return ContactMessage{}, fieldValidationError("message", "is required")
	case utf8.RuneCountInString(message) > maxMessageLen:
		return ContactMessage{}, fieldValidationError("message", "must be at most 5000 characters")
	}
	id, ok := parseMessageID(idStr)
	if !ok {
		return ContactMessage{}, contactNotFoundError()
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return ContactMessage{}, s.internalError(ctx, "reply_begin", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	qtx := s.q.WithTx(tx)

	existing, err := qtx.GetContactMessageByID(ctx, id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContactMessage{}, contactNotFoundError()
		}
		return ContactMessage{}, s.internalError(ctx, "reply_lookup", err)
	}
	updated, err := qtx.ReplyContactMessage(ctx, sqlc.ReplyContactMessageParams{
		ID:              id,
		RepliedByUserID: uuid.NullUUID{UUID: adminID, Valid: true},
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ContactMessage{}, contactNotFoundError()
		}
		return ContactMessage{}, s.internalError(ctx, "reply_update", err)
	}
	if err := audit.Write(ctx, qtx, audit.Entry{
		ActorUserID: &adminID,
		Action:      audit.ActionContactReply,
		EntityType:  "contact_message",
		EntityID:    id.String(),
		Metadata: map[string]any{
			"from":       existing.Status,
			"to":         "replied",
			"replyChars": utf8.RuneCountInString(message),
		},
	}); err != nil {
		return ContactMessage{}, s.internalError(ctx, "reply_audit", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return ContactMessage{}, s.internalError(ctx, "reply_commit", err)
	}
	s.sendContactReply(ctx, updated, message)
	return messageFromRow(updated), nil
}

func (s *Service) sendContactAck(ctx context.Context, row sqlc.ContactMessage) {
	if s.notifier == nil {
		return
	}
	err := s.notifier.SendContactAck(ctx, row.Email, row.Name, notify.ContactEmailData{
		Subject: row.Subject,
		Message: row.Message,
	})
	if err != nil {
		s.logger.WarnContext(ctx, "contact acknowledgement delivery failed",
			"error_type", fmt.Sprintf("%T", err),
		)
	}
}

func (s *Service) sendContactReply(ctx context.Context, row sqlc.ContactMessage, reply string) {
	if s.notifier == nil {
		return
	}
	err := s.notifier.SendContactReply(ctx, row.Email, row.Name, notify.ContactEmailData{
		Subject: row.Subject,
		Message: row.Message,
		Reply:   reply,
	})
	if err != nil {
		s.logger.WarnContext(ctx, "contact reply delivery failed",
			"error_type", fmt.Sprintf("%T", err),
		)
	}
}

type normalizedFilters struct {
	status *string
	q      *string
	Page   int
	Limit  int
}

func validateFilters(filters ContactFilters) (normalizedFilters, error) {
	var details []response.Detail
	out := normalizedFilters{Page: filters.Page, Limit: filters.Limit}

	status := strings.TrimSpace(filters.Status)
	if status != "" {
		if !isValidStatus(status) {
			details = append(details, response.Detail{Field: "status", Issue: statusIssue})
		} else {
			out.status = &status
		}
	}
	q := strings.TrimSpace(filters.Q)
	if q != "" {
		if utf8.RuneCountInString(q) > maxSearchLen {
			details = append(details, response.Detail{Field: "q", Issue: "must be at most 120 characters"})
		} else {
			out.q = &q
		}
	}
	if filters.Page < 1 {
		details = append(details, response.Detail{Field: "page", Issue: "must be at least 1"})
	}
	if filters.Limit < 1 || filters.Limit > maxListLimit {
		details = append(details, response.Detail{Field: "limit", Issue: "must be between 1 and 100"})
	}
	if len(details) > 0 {
		return normalizedFilters{}, validationError(details...)
	}
	return out, nil
}

func canonicalSubjectFor(raw string) (string, bool) {
	for _, canonical := range subjectWhitelist {
		if strings.EqualFold(raw, canonical) {
			return canonical, true
		}
	}
	return "", false
}

func isValidStatus(status string) bool {
	switch status {
	case "new", "read", "replied", "closed":
		return true
	default:
		return false
	}
}

func parseMessageID(raw string) (uuid.UUID, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return uuid.Nil, false
	}
	id, err := uuid.Parse(trimmed)
	if err != nil {
		return uuid.Nil, false
	}
	return id, true
}

func pageOffset(page, limit int) int32 {
	if limit <= 0 {
		return 0
	}
	if int64(page-1) > maxPostgresOff/int64(limit) {
		return int32(maxPostgresOff)
	}
	return int32((page - 1) * limit)
}

func textValue(v *string) pgtype.Text {
	if v == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *v, Valid: true}
}

func newUUID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

func (s *Service) internalError(ctx context.Context, scope string, err error) *HTTPError {
	logger := s.logger
	if logger == nil {
		logger = slog.Default()
	}
	if err != nil {
		logger.ErrorContext(ctx, "contact operation failed",
			"scope", scope,
			"error_type", fmt.Sprintf("%T", err),
		)
	} else {
		logger.ErrorContext(ctx, "contact operation failed", "scope", scope)
	}
	return internalServerError()
}
