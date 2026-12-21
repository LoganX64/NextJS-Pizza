package orders

import (
	"math"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/address"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/pricing"
	"github.com/LoganX64/NextJS-Pizza/backend/internal/response"
)

func testTimestamp(t time.Time) pgtype.Timestamptz {
	return pgtype.Timestamptz{Time: t, Valid: true}
}

func testStringPtr(s string) *string {
	return &s
}

func testFloatPtr(v float64) *float64 {
	return &v
}

func trackingStep(key, label, state string, completedAt *time.Time) TrackingStep {
	return TrackingStep{
		Key:         key,
		Label:       label,
		State:       state,
		CompletedAt: formatTimePointer(completedAt),
	}
}

func TestCanTransitionMatrix(t *testing.T) {
	expected := map[OrderStatus]map[OrderStatus]bool{
		StatusPendingPayment: {
			StatusPlaced:    true,
			StatusCancelled: true,
		},
		StatusPlaced: {
			StatusConfirmed: true,
			StatusCancelled: true,
		},
		StatusConfirmed: {
			StatusPreparing: true,
			StatusCancelled: true,
		},
		StatusPreparing: {
			StatusOutForDelivery: true,
		},
		StatusOutForDelivery: {
			StatusDelivered: true,
		},
		StatusDelivered: {},
		StatusCancelled: {},
	}

	for _, from := range allOrderStatuses {
		for _, to := range allOrderStatuses {
			want := expected[from][to]
			if got := CanTransition(from, to); got != want {
				t.Errorf("CanTransition(%s, %s) = %v, want %v", from, to, got, want)
			}
			if from == to {
				if CanTransition(from, to) {
					t.Errorf("self transition %s -> %s must not be allowed", from, to)
				}
			}
		}
	}

	// Unknown statuses never transition in either direction.
	if CanTransition("unknown", StatusPlaced) {
		t.Error("unknown source status must not transition")
	}
	if CanTransition(StatusPendingPayment, "unknown") {
		t.Error("unknown target status must not be allowed")
	}
	if CanTransition("unknown", "unknown") {
		t.Error("unknown statuses must not transition")
	}
}

func TestAllowedTransitions(t *testing.T) {
	expected := map[OrderStatus][]OrderStatus{
		StatusPendingPayment: {StatusPlaced, StatusCancelled},
		StatusPlaced:         {StatusConfirmed, StatusCancelled},
		StatusConfirmed:      {StatusPreparing, StatusCancelled},
		StatusPreparing:      {StatusOutForDelivery},
		StatusOutForDelivery: {StatusDelivered},
		StatusDelivered:      {},
		StatusCancelled:      {},
	}
	for _, status := range allOrderStatuses {
		got := AllowedTransitions(status)
		if !reflect.DeepEqual(got, expected[status]) {
			t.Errorf("AllowedTransitions(%s) = %v, want %v", status, got, expected[status])
		}
	}

	// The returned slice is a fresh copy and cannot corrupt the matrix.
	first := AllowedTransitions(StatusPendingPayment)
	first[0] = StatusDelivered
	if got := AllowedTransitions(StatusPendingPayment); !reflect.DeepEqual(got, []OrderStatus{StatusPlaced, StatusCancelled}) {
		t.Errorf("AllowedTransitions returned aliased slice: %v", got)
	}

	if got := AllowedTransitions("unknown"); got == nil || len(got) != 0 {
		t.Errorf("AllowedTransitions(unknown) = %#v, want non-nil empty slice", got)
	}
}

func TestStatusHelpers(t *testing.T) {
	for _, status := range allOrderStatuses {
		if !IsValidStatus(string(status)) {
			t.Errorf("IsValidStatus(%q) = false, want true", status)
		}
	}
	for _, raw := range []string{"", "PLACED", "pending", "completed", "unknown"} {
		if IsValidStatus(raw) {
			t.Errorf("IsValidStatus(%q) = true, want false", raw)
		}
	}

	for _, status := range allOrderStatuses {
		want := status == StatusDelivered || status == StatusCancelled
		if got := IsTerminal(status); got != want {
			t.Errorf("IsTerminal(%s) = %v, want %v", status, got, want)
		}
	}
	if IsTerminal("unknown") {
		t.Error("IsTerminal(unknown) = true, want false")
	}
}

func TestInvalidTransitionError(t *testing.T) {
	err := &InvalidTransitionError{From: StatusPlaced, To: StatusDelivered}
	if got, want := err.Error(), "orders: invalid transition from placed to delivered"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
	var nilErr *InvalidTransitionError
	if got := nilErr.Error(); got != "<nil>" {
		t.Errorf("nil Error() = %q, want <nil>", got)
	}
}

func TestBuildTrackingMapping(t *testing.T) {
	placedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	createdAt := placedAt.Add(-time.Minute)
	confirmedAt := placedAt.Add(2 * time.Minute)
	preparingAt := placedAt.Add(5 * time.Minute)
	outForDeliveryAt := placedAt.Add(20 * time.Minute)
	deliveredAt := placedAt.Add(40 * time.Minute)
	deliveredHistoryAt := placedAt.Add(41 * time.Minute)

	marked := func(status OrderStatus) TrackingTimes {
		return TrackingTimes{
			Status:             status,
			PlacedAt:           &placedAt,
			ConfirmedAt:        &confirmedAt,
			CreatedAt:          createdAt,
			DeliveredAt:        &deliveredAt,
			PreparingAt:        &preparingAt,
			OutForDeliveryAt:   &outForDeliveryAt,
			DeliveredHistoryAt: &deliveredHistoryAt,
		}
	}

	pendingSteps := func() []TrackingStep {
		return []TrackingStep{
			trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStatePending, nil),
			trackingStep(TrackingKeyPreparing, "Preparing", TrackingStatePending, nil),
			trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStatePending, nil),
			trackingStep(TrackingKeyDelivered, "Delivered", TrackingStatePending, nil),
		}
	}

	placedSteps := pendingSteps()
	placedSteps[0].State = TrackingStateActive

	preparingSteps := pendingSteps()
	preparingSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)
	preparingSteps[1] = trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateActive, nil)

	outSteps := pendingSteps()
	outSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)
	outSteps[1] = trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateDone, &preparingAt)
	outSteps[2] = trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStateActive, nil)

	deliveredSteps := pendingSteps()
	deliveredSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)
	deliveredSteps[1] = trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateDone, &preparingAt)
	deliveredSteps[2] = trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStateDone, &outForDeliveryAt)
	deliveredSteps[3] = trackingStep(TrackingKeyDelivered, "Delivered", TrackingStateDone, &deliveredAt)

	outFallbackSteps := pendingSteps()
	outFallbackSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)
	outFallbackSteps[1] = trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateDone, &confirmedAt)
	outFallbackSteps[2] = trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStateActive, nil)

	deliveredFallbackSteps := pendingSteps()
	deliveredFallbackSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)
	deliveredFallbackSteps[1] = trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateDone, &preparingAt)
	deliveredFallbackSteps[2] = trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStateDone, &outForDeliveryAt)
	deliveredFallbackSteps[3] = trackingStep(TrackingKeyDelivered, "Delivered", TrackingStateDone, &deliveredHistoryAt)

	cancelledPlacedSteps := pendingSteps()
	cancelledPlacedSteps[0] = trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt)

	cancelledPlaced := marked(StatusCancelled)
	deliveredFallback := marked(StatusDelivered)
	deliveredFallback.DeliveredAt = nil
	preparingFallback := marked(StatusOutForDelivery)
	preparingFallback.PreparingAt = nil
	cancelledWithoutPlaced := marked(StatusCancelled)
	cancelledWithoutPlaced.PlacedAt = nil
	unknown := marked(OrderStatus("mystery"))

	tests := []struct {
		name      string
		in        TrackingTimes
		wantLabel string
		wantSteps []TrackingStep
	}{
		{
			name:      "pending payment",
			in:        marked(StatusPendingPayment),
			wantLabel: "Pending Payment",
			wantSteps: pendingSteps(),
		},
		{
			name:      "placed",
			in:        marked(StatusPlaced),
			wantLabel: "Order Placed",
			wantSteps: placedSteps,
		},
		{
			name:      "confirmed maps like placed",
			in:        marked(StatusConfirmed),
			wantLabel: "Order Placed",
			wantSteps: placedSteps,
		},
		{
			name:      "preparing",
			in:        marked(StatusPreparing),
			wantLabel: "Preparing",
			wantSteps: preparingSteps,
		},
		{
			name:      "out for delivery",
			in:        marked(StatusOutForDelivery),
			wantLabel: "On the Way",
			wantSteps: outSteps,
		},
		{
			name:      "delivered prefers row deliveredAt",
			in:        marked(StatusDelivered),
			wantLabel: "Delivered",
			wantSteps: deliveredSteps,
		},
		{
			name:      "delivered falls back to history",
			in:        deliveredFallback,
			wantLabel: "Delivered",
			wantSteps: deliveredFallbackSteps,
		},
		{
			name:      "canceled after placement",
			in:        cancelledPlaced,
			wantLabel: "Cancelled", //nolint:misspell // API contract uses British spelling
			wantSteps: cancelledPlacedSteps,
		},
		{
			name:      "canceled before placement",
			in:        cancelledWithoutPlaced,
			wantLabel: "Cancelled", //nolint:misspell // API contract uses British spelling
			wantSteps: pendingSteps(),
		},
		{
			name:      "out for delivery falls back to confirmedAt for preparing step",
			in:        preparingFallback,
			wantLabel: "On the Way",
			wantSteps: outFallbackSteps,
		},
		{
			name:      "unknown status is treated as pending",
			in:        unknown,
			wantLabel: "Pending Payment",
			wantSteps: pendingSteps(),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildTrackingMapping(tc.in)
			if got.StatusLabel != tc.wantLabel {
				t.Errorf("StatusLabel = %q, want %q", got.StatusLabel, tc.wantLabel)
			}
			if !reflect.DeepEqual(got.Steps, tc.wantSteps) {
				t.Errorf("Steps = %#v, want %#v", got.Steps, tc.wantSteps)
			}
		})
	}
}

func TestTrackingFromRows(t *testing.T) {
	placedAt := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	createdAt := placedAt.Add(-time.Minute)
	confirmedAt := placedAt.Add(2 * time.Minute)
	preparingAt := placedAt.Add(5 * time.Minute)
	outForDeliveryAt := placedAt.Add(20 * time.Minute)
	deliveredAt := placedAt.Add(40 * time.Minute)
	deliveredHistoryAt := placedAt.Add(41 * time.Minute)
	estimatedAt := placedAt.Add(30 * time.Minute)

	history := []sqlc.OrderStatusHistory{
		{ToStatus: string(StatusPlaced), CreatedAt: testTimestamp(placedAt)},
		{ToStatus: string(StatusPreparing), CreatedAt: testTimestamp(preparingAt)},
		{ToStatus: string(StatusPreparing), CreatedAt: testTimestamp(preparingAt.Add(time.Minute))},
		{ToStatus: string(StatusOutForDelivery), CreatedAt: testTimestamp(outForDeliveryAt)},
		{ToStatus: string(StatusDelivered), CreatedAt: testTimestamp(deliveredHistoryAt)},
	}

	row := sqlc.Order{
		OrderNumber:         "PZ20261201-001",
		Status:              string(StatusPreparing),
		PlacedAt:            testTimestamp(placedAt),
		ConfirmedAt:         testTimestamp(confirmedAt),
		EstimatedDeliveryAt: testTimestamp(estimatedAt),
		CreatedAt:           testTimestamp(createdAt),
	}

	times := trackingTimesFromRows(row, history)
	if times.Status != StatusPreparing {
		t.Errorf("Status = %q, want %q", times.Status, StatusPreparing)
	}
	if times.PlacedAt == nil || !times.PlacedAt.Equal(placedAt) {
		t.Errorf("PlacedAt = %v, want %v", times.PlacedAt, placedAt)
	}
	if times.ConfirmedAt == nil || !times.ConfirmedAt.Equal(confirmedAt) {
		t.Errorf("ConfirmedAt = %v, want %v", times.ConfirmedAt, confirmedAt)
	}
	if times.CreatedAt != createdAt {
		t.Errorf("CreatedAt = %v, want %v", times.CreatedAt, createdAt)
	}
	if times.DeliveredAt != nil {
		t.Errorf("DeliveredAt = %v, want nil", times.DeliveredAt)
	}
	// The first matching history row wins.
	if times.PreparingAt == nil || !times.PreparingAt.Equal(preparingAt) {
		t.Errorf("PreparingAt = %v, want %v", times.PreparingAt, preparingAt)
	}
	if times.OutForDeliveryAt == nil || !times.OutForDeliveryAt.Equal(outForDeliveryAt) {
		t.Errorf("OutForDeliveryAt = %v, want %v", times.OutForDeliveryAt, outForDeliveryAt)
	}
	if times.DeliveredHistoryAt == nil || !times.DeliveredHistoryAt.Equal(deliveredHistoryAt) {
		t.Errorf("DeliveredHistoryAt = %v, want %v", times.DeliveredHistoryAt, deliveredHistoryAt)
	}

	row.Status = string(StatusOutForDelivery)
	tracking := trackingFromRows(row, history[:4])
	if tracking.OrderNumber != row.OrderNumber {
		t.Errorf("OrderNumber = %q, want %q", tracking.OrderNumber, row.OrderNumber)
	}
	if tracking.Status != row.Status {
		t.Errorf("Status = %q, want %q", tracking.Status, row.Status)
	}
	if tracking.StatusLabel != "On the Way" {
		t.Errorf("StatusLabel = %q, want %q", tracking.StatusLabel, "On the Way")
	}
	if tracking.EstimatedDeliveryAt == nil || *tracking.EstimatedDeliveryAt != estimatedAt.Format(time.RFC3339) {
		t.Errorf("EstimatedDeliveryAt = %v, want %s", tracking.EstimatedDeliveryAt, estimatedAt.Format(time.RFC3339))
	}
	wantSteps := []TrackingStep{
		trackingStep(TrackingKeyOrderPlaced, "Order Placed", TrackingStateDone, &placedAt),
		trackingStep(TrackingKeyPreparing, "Preparing", TrackingStateDone, &preparingAt),
		trackingStep(TrackingKeyOnTheWay, "On the Way", TrackingStateActive, nil),
		trackingStep(TrackingKeyDelivered, "Delivered", TrackingStatePending, nil),
	}
	if !reflect.DeepEqual(tracking.Steps, wantSteps) {
		t.Errorf("Steps = %#v, want %#v", tracking.Steps, wantSteps)
	}
	if len(tracking.History) != 4 {
		t.Fatalf("len(History) = %d, want 4", len(tracking.History))
	}
	wantHistory := orderStatusHistoryFromRow(history[0])
	if !reflect.DeepEqual(tracking.History[0], wantHistory) {
		t.Errorf("History[0] = %#v, want %#v", tracking.History[0], wantHistory)
	}

	// Empty history still emits non-nil slices.
	empty := trackingFromRows(row, nil)
	if empty.History == nil || len(empty.History) != 0 {
		t.Errorf("empty History = %#v, want non-nil empty slice", empty.History)
	}
	if empty.Steps == nil || len(empty.Steps) != 4 {
		t.Errorf("empty Steps = %#v, want 4 steps", empty.Steps)
	}

	// Delivered uses the row deliveredAt first and falls back to the history row.
	deliveredRow := sqlc.Order{
		OrderNumber: "PZ20261201-002",
		Status:      string(StatusDelivered),
		PlacedAt:    testTimestamp(placedAt),
		DeliveredAt: testTimestamp(deliveredAt),
	}
	deliveredTracking := trackingFromRows(deliveredRow, history)
	if got, want := deliveredTracking.Steps[3].CompletedAt, formatTimePointer(&deliveredAt); got == nil || want == nil || *got != *want {
		t.Errorf("delivered CompletedAt = %v, want %v", got, want)
	}
	deliveredRow.DeliveredAt = pgtype.Timestamptz{}
	deliveredTracking = trackingFromRows(deliveredRow, history)
	if got, want := deliveredTracking.Steps[3].CompletedAt, formatTimePointer(&deliveredHistoryAt); got == nil || want == nil || *got != *want {
		t.Errorf("delivered fallback CompletedAt = %v, want %v", got, want)
	}
}

func TestOrderNumberFor(t *testing.T) {
	kolkata, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation(Asia/Kolkata): %v", err)
	}
	ist := time.FixedZone("IST", 5*3600+30*60)

	tests := []struct {
		name string
		now  time.Time
		loc  *time.Location
		seq  int
		want string
	}{
		{
			name: "kolkata local date rolls over at UTC evening",
			now:  time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC),
			loc:  kolkata,
			seq:  1,
			want: "PZ20261201-001",
		},
		{
			name: "kolkata still previous local day before midnight",
			now:  time.Date(2026, 11, 30, 18, 29, 59, 0, time.UTC),
			loc:  kolkata,
			seq:  7,
			want: "PZ20261130-007",
		},
		{
			name: "same instant stays on UTC date when location is UTC",
			now:  time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC),
			loc:  time.UTC,
			seq:  1,
			want: "PZ20261130-001",
		},
		{
			name: "nil location falls back to UTC",
			now:  time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC),
			loc:  nil,
			seq:  42,
			want: "PZ20261130-042",
		},
		{
			name: "fixed IST offset converts into local date",
			now:  time.Date(2026, 11, 30, 19, 0, 0, 0, time.UTC),
			loc:  ist,
			seq:  5,
			want: "PZ20261201-005",
		},
		{
			name: "sequence is zero padded to three digits",
			now:  time.Date(2026, 12, 1, 5, 0, 0, 0, time.UTC),
			loc:  kolkata,
			seq:  3,
			want: "PZ20261201-003",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := OrderNumberFor(tc.now, tc.loc, tc.seq); got != tc.want {
				t.Errorf("OrderNumberFor() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestNormalizeCancellationReason(t *testing.T) {
	if got, err := normalizeCancellationReason(nil); err != nil || got != nil {
		t.Errorf("nil reason = (%v, %v), want (nil, nil)", got, err)
	}
	for _, raw := range []string{"", "   ", "\t\n "} {
		if got, err := normalizeCancellationReason(&raw); err != nil || got != nil {
			t.Errorf("blank reason %q = (%v, %v), want (nil, nil)", raw, got, err)
		}
	}

	raw := "  ordered the wrong size  "
	got, err := normalizeCancellationReason(&raw)
	if err != nil {
		t.Fatalf("trimmed reason error: %v", err)
	}
	if got == nil || *got != "ordered the wrong size" {
		t.Errorf("trimmed reason = %v, want %q", got, "ordered the wrong size")
	}

	exact := strings.Repeat("é", 500)
	if got, err := normalizeCancellationReason(&exact); err != nil || got == nil || *got != exact {
		t.Errorf("500-rune reason = (%v, %v), want accepted", got, err)
	}
	tooLong := strings.Repeat("a", 501)
	got, err = normalizeCancellationReason(&tooLong)
	if got != nil {
		t.Errorf("501-rune reason = %v, want nil", got)
	}
	if err == nil {
		t.Fatal("501-rune reason error = nil, want validation error")
	}
	if err.Status != 400 || err.Code != response.CodeValidationError || err.Message != "validation failed" {
		t.Errorf("501-rune reason error = %+v", err)
	}
	if len(err.Details) != 1 || err.Details[0].Field != "reason" || err.Details[0].Issue != "must be at most 500 characters" {
		t.Errorf("501-rune reason details = %+v", err.Details)
	}
}

func TestNormalizeIdempotencyKey(t *testing.T) {
	if got, err := normalizeOptionalIdempotencyKey(nil); err != nil || got != nil {
		t.Errorf("nil key = (%v, %v), want (nil, nil)", got, err)
	}
	for _, raw := range []string{"", "   ", "\t"} {
		if got, err := normalizeOptionalIdempotencyKey(&raw); err != nil || got != nil {
			t.Errorf("blank key %q = (%v, %v), want (nil, nil)", raw, got, err)
		}
	}
	raw := "  key-123  "
	got, err := normalizeIdempotencyKey(raw)
	if err != nil || got == nil || *got != "key-123" {
		t.Errorf("normalizeIdempotencyKey(%q) = (%v, %v), want key-123", raw, got, err)
	}

	exact := strings.Repeat("k", 255)
	if got, err := normalizeIdempotencyKey(exact); err != nil || got == nil || *got != exact {
		t.Errorf("255-char key = (%v, %v), want accepted", got, err)
	}
	tooLong := strings.Repeat("k", 256)
	got, err = normalizeIdempotencyKey(tooLong)
	if got != nil {
		t.Errorf("256-char key = %v, want nil", got)
	}
	if err == nil {
		t.Fatal("256-char key error = nil, want validation error")
	}
	if err.Status != 400 || err.Code != response.CodeValidationError {
		t.Errorf("256-char key error = %+v", err)
	}
	if len(err.Details) != 1 || err.Details[0].Field != "Idempotency-Key" || err.Details[0].Issue != "must be at most 255 characters" {
		t.Errorf("256-char key details = %+v", err.Details)
	}
}

func testDetailIssue(t *testing.T, httpErr *HTTPError, field string) string {
	t.Helper()
	for _, detail := range httpErr.Details {
		if detail.Field == field {
			return detail.Issue
		}
	}
	return ""
}

func TestNormalizeInlineAddressValid(t *testing.T) {
	line2 := "  Flat 4  "
	country := "  IN  "
	in := address.AddressInput{
		Label:         testStringPtr("Home"),
		RecipientName: "  Asha Rao  ",
		Phone:         "98765 43210",
		Line1:         "  12 Connaught Place  ",
		Line2:         &line2,
		City:          "  New Delhi  ",
		State:         "  Delhi  ",
		PostalCode:    " 110001 ",
		Country:       &country,
		Latitude:      testFloatPtr(28.6139),
		Longitude:     testFloatPtr(77.2090),
		IsDefault:     true,
	}
	snapshot, httpErr := normalizeInlineAddress(in)
	if httpErr != nil {
		t.Fatalf("normalizeInlineAddress() error = %+v", httpErr)
	}
	want := AddressSnapshot{
		RecipientName: "Asha Rao",
		Phone:         "+919876543210",
		Line1:         "12 Connaught Place",
		Line2:         testStringPtr("Flat 4"),
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110001",
		Country:       "IN",
	}
	if !reflect.DeepEqual(snapshot, want) {
		t.Errorf("snapshot = %+v, want %+v", snapshot, want)
	}
}

func TestNormalizeInlineAddressDefaults(t *testing.T) {
	blankLine2 := "   "
	in := address.AddressInput{
		RecipientName: "Asha Rao",
		Phone:         "9876543210",
		Line1:         "12 Connaught Place",
		Line2:         &blankLine2,
		City:          "New Delhi",
		State:         "new delhi",
		PostalCode:    "110001",
	}
	snapshot, httpErr := normalizeInlineAddress(in)
	if httpErr != nil {
		t.Fatalf("normalizeInlineAddress() error = %+v", httpErr)
	}
	if snapshot.Country != "IN" {
		t.Errorf("Country = %q, want IN", snapshot.Country)
	}
	if snapshot.Line2 != nil {
		t.Errorf("Line2 = %v, want nil", snapshot.Line2)
	}
	if snapshot.State != "new delhi" {
		t.Errorf("State = %q, want trimmed original state", snapshot.State)
	}
}

func TestNormalizeInlineAddressValidation(t *testing.T) {
	in := address.AddressInput{
		RecipientName: "",
		Phone:         "12345",
		Line1:         "   ",
		City:          "",
		State:         "",
		PostalCode:    "123",
		Country:       testStringPtr("   "),
		Latitude:      testFloatPtr(91),
		Longitude:     testFloatPtr(-181),
	}
	_, httpErr := normalizeInlineAddress(in)
	if httpErr == nil {
		t.Fatal("normalizeInlineAddress() error = nil, want validation error")
	}
	if httpErr.Status != 400 || httpErr.Code != response.CodeValidationError || httpErr.Message != "validation failed" {
		t.Fatalf("error = %+v", httpErr)
	}
	wantIssues := map[string]string{
		"recipientName": "is required",
		"phone":         "phone number must be a valid 10-digit Indian mobile number",
		"line1":         "is required",
		"city":          "is required",
		"state":         "is required",
		"postalCode":    "must be exactly 6 digits",
		"country":       "is required",
		"latitude":      "must be between -90 and 90",
		"longitude":     "must be between -180 and 180",
	}
	if len(httpErr.Details) != len(wantIssues) {
		t.Fatalf("details = %+v, want %d issues", httpErr.Details, len(wantIssues))
	}
	for field, wantIssue := range wantIssues {
		if got := testDetailIssue(t, httpErr, field); got != wantIssue {
			t.Errorf("detail[%s] = %q, want %q", field, got, wantIssue)
		}
	}

	// Recipient name length, blank phone, non-finite coordinates.
	tooLongName := strings.Repeat("a", 121)
	invalid := address.AddressInput{
		RecipientName: tooLongName,
		Phone:         "   ",
		Line1:         "Line",
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110001",
		Latitude:      testFloatPtr(math.NaN()),
		Longitude:     testFloatPtr(math.Inf(1)),
	}
	_, httpErr = normalizeInlineAddress(invalid)
	if httpErr == nil || httpErr.Status != 400 {
		t.Fatalf("invalid address error = %+v, want 400", httpErr)
	}
	checks := map[string]string{
		"recipientName": "must be at most 120 characters",
		"phone":         "is required",
		"latitude":      "must be between -90 and 90",
		"longitude":     "must be between -180 and 180",
	}
	for field, wantIssue := range checks {
		if got := testDetailIssue(t, httpErr, field); got != wantIssue {
			t.Errorf("detail[%s] = %q, want %q", field, got, wantIssue)
		}
	}
}

func TestNormalizeInlineAddressServiceability(t *testing.T) {
	validBase := address.AddressInput{
		RecipientName: "Asha Rao",
		Phone:         "9876543210",
		Line1:         "12 Connaught Place",
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110001",
	}

	t.Run("outside Delhi state and postal prefix", func(t *testing.T) {
		in := validBase
		in.State = "Haryana"
		in.PostalCode = "121001"
		_, httpErr := normalizeInlineAddress(in)
		if httpErr == nil {
			t.Fatal("error = nil, want 422")
		}
		if httpErr.Status != 422 || httpErr.Code != response.CodeDeliveryNotServiceable {
			t.Fatalf("error = %+v", httpErr)
		}
		if httpErr.Message != "delivery is only available within Delhi" {
			t.Errorf("Message = %q", httpErr.Message)
		}
		if len(httpErr.Details) != 2 {
			t.Fatalf("details = %+v, want 2 issues", httpErr.Details)
		}
		if got := testDetailIssue(t, httpErr, "state"); got != "must be Delhi or New Delhi" {
			t.Errorf("state detail = %q", got)
		}
		if got := testDetailIssue(t, httpErr, "postalCode"); got != "must start with 110" {
			t.Errorf("postalCode detail = %q", got)
		}
	})

	t.Run("state only invalid", func(t *testing.T) {
		in := validBase
		in.State = "Mumbai"
		_, httpErr := normalizeInlineAddress(in)
		if httpErr == nil || httpErr.Status != 422 || httpErr.Code != response.CodeDeliveryNotServiceable {
			t.Fatalf("error = %+v, want 422 DELIVERY_AREA_NOT_SERVICEABLE", httpErr)
		}
		if len(httpErr.Details) != 1 || httpErr.Details[0].Field != "state" {
			t.Errorf("details = %+v, want only state", httpErr.Details)
		}
	})

	t.Run("postal prefix only invalid", func(t *testing.T) {
		in := validBase
		in.PostalCode = "121001"
		_, httpErr := normalizeInlineAddress(in)
		if httpErr == nil || httpErr.Status != 422 || httpErr.Code != response.CodeDeliveryNotServiceable {
			t.Fatalf("error = %+v, want 422 DELIVERY_AREA_NOT_SERVICEABLE", httpErr)
		}
		if len(httpErr.Details) != 1 || httpErr.Details[0].Field != "postalCode" {
			t.Errorf("details = %+v, want only postalCode", httpErr.Details)
		}
	})

	t.Run("field validation wins over serviceability", func(t *testing.T) {
		in := validBase
		in.State = "Haryana"
		in.PostalCode = "121001"
		in.City = ""
		_, httpErr := normalizeInlineAddress(in)
		if httpErr == nil || httpErr.Status != 400 || httpErr.Code != response.CodeValidationError {
			t.Fatalf("error = %+v, want 400 VALIDATION_ERROR", httpErr)
		}
		if got := testDetailIssue(t, httpErr, "city"); got != "is required" {
			t.Errorf("city detail = %q", got)
		}
	})
}

func TestDelhiServiceabilityHelpers(t *testing.T) {
	stateTests := []struct {
		state string
		want  bool
	}{
		{"Delhi", true},
		{"delhi", true},
		{"New Delhi", true},
		{"  new delhi  ", true},
		{"DELHI", true},
		{"Delhi NCR", false},
		{"Haryana", false},
		{"", false},
	}
	for _, tc := range stateTests {
		if got := isDelhiState(tc.state); got != tc.want {
			t.Errorf("isDelhiState(%q) = %v, want %v", tc.state, got, tc.want)
		}
	}

	serviceableTests := []struct {
		state      string
		postalCode string
		want       bool
	}{
		{"Delhi", "110001", true},
		{"New Delhi", "110011", true},
		{"delhi", "110099", true},
		{"Haryana", "110001", false},
		{"Delhi", "121001", false},
		{"Delhi", "", false},
		{"", "110001", false},
		{"Mumbai", "400001", false},
	}
	for _, tc := range serviceableTests {
		if got := isServiceable(tc.state, tc.postalCode); got != tc.want {
			t.Errorf("isServiceable(%q, %q) = %v, want %v", tc.state, tc.postalCode, got, tc.want)
		}
	}
}

func TestAddressSnapshotFromRow(t *testing.T) {
	row := sqlc.Address{
		Label:         pgtype.Text{String: "Home", Valid: true},
		RecipientName: "Asha Rao",
		Phone:         "+919876543210",
		Line1:         "12 Connaught Place",
		Line2:         pgtype.Text{String: "Flat 4", Valid: true},
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110001",
		Country:       "IN",
		IsDefault:     true,
	}
	got := addressSnapshotFromRow(row)
	want := AddressSnapshot{
		RecipientName: "Asha Rao",
		Phone:         "+919876543210",
		Line1:         "12 Connaught Place",
		Line2:         testStringPtr("Flat 4"),
		City:          "New Delhi",
		State:         "Delhi",
		PostalCode:    "110001",
		Country:       "IN",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("snapshot = %+v, want %+v", got, want)
	}
	row.Line2 = pgtype.Text{}
	if got := addressSnapshotFromRow(row); got.Line2 != nil {
		t.Errorf("invalid line2 snapshot = %v, want nil", got.Line2)
	}
}

func TestProductUnavailableError(t *testing.T) {
	toppingReason := pricing.UnavailableTopping
	lines := []pricing.Line{
		{IsAvailable: true},
		{IsAvailable: false},
		{IsAvailable: false, UnavailableReason: &toppingReason},
	}
	httpErr := productUnavailableError(lines)
	if httpErr.Status != 409 || httpErr.Code != response.CodeProductUnavailable {
		t.Fatalf("error = %+v", httpErr)
	}
	if httpErr.Message != pricing.UnavailableProduct.Message() {
		t.Errorf("Message = %q, want %q", httpErr.Message, pricing.UnavailableProduct.Message())
	}
	if len(httpErr.Details) != 2 {
		t.Fatalf("details = %+v, want 2 issues", httpErr.Details)
	}
	if httpErr.Details[0].Field != "items[1]" || httpErr.Details[0].Issue != pricing.UnavailableProduct.Message() {
		t.Errorf("details[0] = %+v", httpErr.Details[0])
	}
	if httpErr.Details[1].Field != "items[2]" || httpErr.Details[1].Issue != pricing.UnavailableTopping.Message() {
		t.Errorf("details[1] = %+v", httpErr.Details[1])
	}
}
