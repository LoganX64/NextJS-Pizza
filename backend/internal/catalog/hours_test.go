package catalog

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

// 2024-01-07 is a Sunday; the week below runs Sunday(0)..Saturday(6).

func hourRow(day int16, closed bool, opensMinutes, closesMinutes int) sqlc.OpeningHour {
	row := sqlc.OpeningHour{DayOfWeek: day, IsClosed: closed}
	if !closed {
		row.OpensAt = pgtype.Time{Microseconds: int64(opensMinutes) * 60_000_000, Valid: true}
		row.ClosesAt = pgtype.Time{Microseconds: int64(closesMinutes) * 60_000_000, Valid: true}
	}
	return row
}

func jan2024(dayOfMonth, hour, minute int, locs ...*time.Location) time.Time {
	loc := time.UTC
	if len(locs) > 0 && locs[0] != nil {
		loc = locs[0]
	}
	return time.Date(2024, time.January, dayOfMonth, hour, minute, 0, 0, loc)
}

func TestIsOpenNowSameDayBoundaries(t *testing.T) {
	// Wednesday (3): 11:00–23:00. Opening inclusive, closing exclusive.
	schedule := buildSchedule([]sqlc.OpeningHour{hourRow(3, false, 11*60, 23*60)})
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"before open", jan2024(10, 10, 59), false},
		{"at open inclusive", jan2024(10, 11, 0), true},
		{"inside", jan2024(10, 12, 30), true},
		{"just before close", jan2024(10, 22, 59), true},
		{"at close exclusive", jan2024(10, 23, 0), false},
		{"after close", jan2024(10, 23, 1), false},
		{"missing day", jan2024(11, 12, 0), false},
	}
	for _, tc := range cases {
		if got := isOpenNow(tc.now, time.UTC, schedule); got != tc.want {
			t.Errorf("%s: isOpenNow(%v) = %v, want %v", tc.name, tc.now, got, tc.want)
		}
	}
}

func TestIsOpenNowOvernightClosesNextDay(t *testing.T) {
	// Friday (5): 11:00–02:00, crossing midnight into Saturday (6).
	schedule := buildSchedule([]sqlc.OpeningHour{hourRow(5, false, 11*60, 2*60)})
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"friday before open", jan2024(12, 10, 59), false},
		{"friday evening", jan2024(12, 23, 30), true},
		{"saturday at midnight", jan2024(13, 0, 0), true},
		{"saturday after midnight", jan2024(13, 1, 59), true},
		{"saturday at close exclusive", jan2024(13, 2, 0), false},
		{"saturday afternoon closed", jan2024(13, 12, 0), false},
		{"thursday early morning no window", jan2024(11, 1, 0), false},
	}
	for _, tc := range cases {
		if got := isOpenNow(tc.now, time.UTC, schedule); got != tc.want {
			t.Errorf("%s: isOpenNow(%v) = %v, want %v", tc.name, tc.now, got, tc.want)
		}
	}
}

func TestIsOpenNowMidnightClose(t *testing.T) {
	// Friday (5): 11:00–00:00 ends exactly at midnight.
	schedule := buildSchedule([]sqlc.OpeningHour{hourRow(5, false, 11*60, 0)})
	if !isOpenNow(jan2024(12, 23, 59), time.UTC, schedule) {
		t.Error("friday 23:59 should be open")
	}
	if isOpenNow(jan2024(13, 0, 0), time.UTC, schedule) {
		t.Error("saturday 00:00 should be closed (midnight close is exclusive)")
	}
}

func TestIsOpenNowClosedMissingAndEqualTimes(t *testing.T) {
	schedule := buildSchedule([]sqlc.OpeningHour{
		hourRow(0, false, 11*60, 2*60),  // Sunday overnight into Monday
		hourRow(1, true, 0, 0),          // Monday closed
		hourRow(3, false, 11*60, 11*60), // Wednesday equal times: invalid, treated closed
	})
	if !isOpenNow(jan2024(8, 1, 0), time.UTC, schedule) {
		t.Error("monday 01:00 should be open via sunday overnight window")
	}
	if isOpenNow(jan2024(8, 12, 0), time.UTC, schedule) {
		t.Error("monday noon should be closed (closed day)")
	}
	if isOpenNow(jan2024(9, 12, 0), time.UTC, schedule) {
		t.Error("tuesday noon should be closed (missing day)")
	}
	if isOpenNow(jan2024(10, 11, 0), time.UTC, schedule) {
		t.Error("wednesday 11:00 should be closed (equal open/close times)")
	}
}

func TestIsOpenNowTimezoneConversion(t *testing.T) {
	loc, err := time.LoadLocation("Asia/Kolkata")
	if err != nil {
		t.Fatalf("LoadLocation(Asia/Kolkata): %v", err)
	}
	// Wednesday (3) 11:00–23:00 IST == 05:30–17:30 UTC.
	schedule := buildSchedule([]sqlc.OpeningHour{hourRow(3, false, 11*60, 23*60)})
	cases := []struct {
		name string
		now  time.Time
		want bool
	}{
		{"10:59 IST", jan2024(10, 5, 29), false},
		{"11:00 IST inclusive", jan2024(10, 5, 30), true},
		{"12:00 IST", jan2024(10, 6, 30), true},
		{"22:59 IST", jan2024(10, 17, 29), true},
		{"23:00 IST exclusive", jan2024(10, 17, 30), false},
	}
	for _, tc := range cases {
		if got := isOpenNow(tc.now, loc, schedule); got != tc.want {
			t.Errorf("%s: isOpenNow(%v) = %v, want %v", tc.name, tc.now, got, tc.want)
		}
	}
}

func TestServiceClockInjection(t *testing.T) {
	fixed := time.Date(2024, time.January, 10, 12, 0, 0, 0, time.UTC)
	svc := &Service{clock: func() time.Time { return fixed }}
	if got := svc.now(); !got.Equal(fixed) {
		t.Errorf("now() = %v, want injected %v", got, fixed)
	}

	// WithClock option wires the injected clock through NewService options.
	svc2 := &Service{}
	WithClock(func() time.Time { return fixed })(svc2)
	if got := svc2.now(); !got.Equal(fixed) {
		t.Errorf("WithClock now() = %v, want %v", got, fixed)
	}

	// A nil clock falls back to time.Now rather than panicking.
	svc3 := &Service{}
	before := time.Now()
	got := svc3.now()
	if got.Before(before) || got.After(time.Now()) {
		t.Errorf("fallback now() = %v, want ~%v", got, before)
	}
}
