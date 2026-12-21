package catalog

import (
	"fmt"
	"time"
	_ "time/tzdata"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/LoganX64/NextJS-Pizza/backend/db/sqlc"
)

const minutesPerDay = 24 * 60

var dayLabels = [7]string{
	"Sunday",
	"Monday",
	"Tuesday",
	"Wednesday",
	"Thursday",
	"Friday",
	"Saturday",
}

// scheduleWindow is one open day window in local minute-of-day values.
type scheduleWindow struct {
	open   bool
	opens  int
	closes int
}

func microsToMinuteOfDay(micros int64) int {
	// A stored 24:00 (midnight at the end of the day) normalizes to 00:00.
	return int(micros/60_000_000) % minutesPerDay
}

func timeOfDayString(t pgtype.Time) *string {
	if !t.Valid {
		return nil
	}
	minutes := microsToMinuteOfDay(t.Microseconds)
	if minutes < 0 || minutes > minutesPerDay {
		return nil
	}
	value := fmt.Sprintf("%02d:%02d", minutes/60, minutes%60)
	return &value
}

func openingHourDTO(row sqlc.OpeningHour) OpeningHour {
	label := ""
	if row.DayOfWeek >= 0 && int(row.DayOfWeek) < len(dayLabels) {
		label = dayLabels[row.DayOfWeek]
	}
	dto := OpeningHour{
		DayOfWeek: int(row.DayOfWeek),
		DayLabel:  label,
		IsClosed:  row.IsClosed,
	}
	if !row.IsClosed {
		dto.OpensAt = timeOfDayString(row.OpensAt)
		dto.ClosesAt = timeOfDayString(row.ClosesAt)
	}
	return dto
}

func buildSchedule(rows []sqlc.OpeningHour) map[int]scheduleWindow {
	schedule := make(map[int]scheduleWindow, len(rows))
	for _, row := range rows {
		day := int(row.DayOfWeek)
		if day < 0 || day > 6 {
			continue
		}
		if row.IsClosed || !row.OpensAt.Valid || !row.ClosesAt.Valid {
			continue
		}
		opens := microsToMinuteOfDay(row.OpensAt.Microseconds)
		closes := microsToMinuteOfDay(row.ClosesAt.Microseconds)
		if opens < 0 || opens > minutesPerDay || closes < 0 || closes > minutesPerDay {
			continue
		}
		if opens == closes {
			continue
		}
		schedule[day] = scheduleWindow{open: true, opens: opens, closes: closes}
	}
	return schedule
}

// IsOpenNow reports whether now falls inside the weekly opening-hours schedule
// in the given IANA location. Opening is inclusive and closing is exclusive.
func IsOpenNow(now time.Time, loc *time.Location, rows []sqlc.OpeningHour) bool {
	return isOpenNow(now, loc, buildSchedule(rows))
}

// isOpenNow reports whether now falls inside the weekly schedule in the given
// IANA location. Opening is inclusive and closing is exclusive. A window whose
// closes value is earlier than opens continues past midnight into the next day
// (closes == 00:00 means it ends exactly at midnight).
func isOpenNow(now time.Time, loc *time.Location, schedule map[int]scheduleWindow) bool {
	if loc == nil {
		loc = time.UTC
	}
	local := now.In(loc)
	today := int(local.Weekday())
	minute := local.Hour()*60 + local.Minute()

	if w, ok := schedule[today]; ok && w.open {
		switch {
		case w.closes > w.opens:
			if minute >= w.opens && minute < w.closes {
				return true
			}
		case w.closes < w.opens:
			if minute >= w.opens {
				return true
			}
		}
	}

	prev := (today + 6) % 7
	if w, ok := schedule[prev]; ok && w.open && w.closes < w.opens {
		if minute < w.closes {
			return true
		}
	}
	return false
}
