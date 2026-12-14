package domain

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"time"
	_ "time/tzdata"

	"quotasim/internal/catalog"
)

const weekMinutes = 7 * 24 * 60

// ReferenceWeekMonday returns the fixed Monday anchor for the v0.1 reference
// week (SPEC §8 fixed clock 2026-12-14T00:00:00Z).
func ReferenceWeekMonday() time.Time {
	return time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
}

// WeekInterval is a half-open [Start, End) interval measured in minutes from
// Monday 00:00 UTC within a 7-day UTC week. Both bounds are in [0, weekMinutes].
type WeekInterval struct {
	Start int
	End   int
}

// TimeWeighting is the weekly overlap partition for one price schedule.
type TimeWeighting struct {
	// WindowShares holds share_w aligned with PriceSchedule.Windows.
	WindowShares []float64
	BaseShare    float64
	Multiplier   float64
}

type weekProjection struct {
	intervals    []WeekInterval
	totalMinutes int
}

// ProjectActiveHours projects a time profile's active hours for the local
// calendar week starting on referenceMonday into UTC week intervals.
// referenceMonday's civil date is interpreted as Monday in the profile's zone.
func ProjectActiveHours(profile catalog.TimeProfile, referenceMonday time.Time) ([]WeekInterval, error) {
	projection, err := projectTimeProfile(profile, referenceMonday)
	if err != nil {
		return nil, err
	}
	intervals := make([]WeekInterval, len(projection.intervals))
	copy(intervals, projection.intervals)
	return intervals, nil
}

// ComputeTimeWeighting computes the overlap shares of an offering's UTC price
// windows with the projected active hours for referenceMonday.
func ComputeTimeWeighting(
	offering catalog.Offering,
	profile catalog.TimeProfile,
	referenceMonday time.Time,
) (TimeWeighting, error) {
	projection, err := projectTimeProfile(profile, referenceMonday)
	if err != nil {
		return TimeWeighting{}, err
	}
	shares, baseShare, multiplier, err := projection.priceShares(offering.PriceSchedule.Windows)
	if err != nil {
		return TimeWeighting{}, fmt.Errorf("offering %q: %w", offering.ID, err)
	}
	return TimeWeighting{
		WindowShares: shares,
		BaseShare:    baseShare,
		Multiplier:   multiplier,
	}, nil
}

// EffectiveMultiplier returns the time-weighted multiplier for an offering.
func EffectiveMultiplier(
	offering catalog.Offering,
	profile catalog.TimeProfile,
	referenceMonday time.Time,
) (float64, error) {
	weighting, err := ComputeTimeWeighting(offering, profile, referenceMonday)
	if err != nil {
		return 0, err
	}
	return weighting.Multiplier, nil
}

func projectTimeProfile(profile catalog.TimeProfile, referenceMonday time.Time) (weekProjection, error) {
	loc, err := loadTimezone(profile.Timezone)
	if err != nil {
		return weekProjection{}, err
	}
	if len(profile.ActiveHours) == 0 {
		return weekProjection{}, errors.New("domain: time_profile.active_hours must not be empty")
	}

	year, month, day := referenceMonday.Date()
	utcWeekStart := time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
	var intervals []WeekInterval
	for i, active := range profile.ActiveHours {
		if len(active.Days) == 0 {
			return weekProjection{}, fmt.Errorf("domain: active interval %d: days must not be empty", i)
		}
		start, err := parseClockMinutes(active.Start)
		if err != nil {
			return weekProjection{}, fmt.Errorf("domain: active interval %d: %w", i, err)
		}
		end, err := parseClockMinutes(active.End)
		if err != nil {
			return weekProjection{}, fmt.Errorf("domain: active interval %d: %w", i, err)
		}
		if start == end {
			return weekProjection{}, fmt.Errorf("domain: active interval %d: duration must be > 0", i)
		}
		for _, dayName := range active.Days {
			dayIdx, ok := weekdayIndex(dayName)
			if !ok {
				return weekProjection{}, fmt.Errorf("domain: active interval %d: unknown day %q", i, dayName)
			}
			// The reference anchor is Monday, so dayIdx is the local day offset.
			startLocal := time.Date(
				year, month, day+dayIdx, start/60, start%60, 0, 0, loc,
			)
			endDayOffset := dayIdx
			if end < start {
				endDayOffset++
			}
			endLocal := time.Date(
				year, month, day+endDayOffset, end/60, end%60, 0, 0, loc,
			)
			startUTC := startLocal.UTC()
			endUTC := endLocal.UTC()
			duration := int(endUTC.Sub(startUTC) / time.Minute)
			if duration <= 0 {
				return weekProjection{}, fmt.Errorf("domain: active interval %d: projected duration must be > 0", i)
			}
			position := modMinutes(int(startUTC.Sub(utcWeekStart)/time.Minute), weekMinutes)
			remaining := duration
			for remaining > 0 {
				chunk := weekMinutes - position
				if chunk > remaining {
					chunk = remaining
				}
				intervals = append(intervals, WeekInterval{
					Start: position,
					End:   position + chunk,
				})
				remaining -= chunk
				position = 0
			}
		}
	}

	intervals = mergeWeekIntervals(intervals)
	totalMinutes := 0
	for _, interval := range intervals {
		totalMinutes += interval.End - interval.Start
	}
	if totalMinutes <= 0 {
		return weekProjection{}, errors.New("domain: active profile has zero projected duration")
	}
	return weekProjection{intervals: intervals, totalMinutes: totalMinutes}, nil
}

func (p weekProjection) priceShares(windows []catalog.PriceWindow) ([]float64, float64, float64, error) {
	shares := make([]float64, len(windows))
	totalShare := 0.0
	for i, window := range windows {
		windowIntervals, err := expandPriceWindow(window)
		if err != nil {
			return nil, 0, 0, fmt.Errorf("price window %d: %w", i, err)
		}
		overlapMinutes := 0
		for _, windowInterval := range windowIntervals {
			for _, activeInterval := range p.intervals {
				start := maxInt(activeInterval.Start, windowInterval.Start)
				end := minInt(activeInterval.End, windowInterval.End)
				if end > start {
					overlapMinutes += end - start
				}
			}
		}
		share := float64(overlapMinutes) / float64(p.totalMinutes)
		shares[i] = share
		totalShare += share
	}
	baseShare := 1 - totalShare
	multiplier := baseShare
	for i, window := range windows {
		multiplier += shares[i] * window.Multiplier
	}
	return shares, baseShare, multiplier, nil
}

func expandPriceWindow(window catalog.PriceWindow) ([]WeekInterval, error) {
	if len(window.Days) == 0 {
		return nil, errors.New("days must not be empty")
	}
	start, err := parseClockMinutes(window.Start)
	if err != nil {
		return nil, err
	}
	end, err := parseClockMinutes(window.End)
	if err != nil {
		return nil, err
	}
	if start == end {
		return nil, errors.New("duration must be > 0")
	}

	var intervals []WeekInterval
	for _, dayName := range window.Days {
		dayIdx, ok := weekdayIndex(dayName)
		if !ok {
			return nil, fmt.Errorf("unknown day %q", dayName)
		}
		if start < end {
			intervals = append(intervals, WeekInterval{
				Start: dayIdx*1440 + start,
				End:   dayIdx*1440 + end,
			})
			continue
		}
		intervals = append(intervals, WeekInterval{
			Start: dayIdx*1440 + start,
			End:   (dayIdx + 1) * 1440,
		})
		if dayIdx == 6 {
			intervals = append(intervals, WeekInterval{Start: 0, End: end})
		} else {
			intervals = append(intervals, WeekInterval{
				Start: (dayIdx + 1) * 1440,
				End:   (dayIdx+1)*1440 + end,
			})
		}
	}
	return intervals, nil
}

func mergeWeekIntervals(intervals []WeekInterval) []WeekInterval {
	if len(intervals) == 0 {
		return nil
	}
	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].Start == intervals[j].Start {
			return intervals[i].End < intervals[j].End
		}
		return intervals[i].Start < intervals[j].Start
	})
	merged := []WeekInterval{intervals[0]}
	for _, interval := range intervals[1:] {
		last := &merged[len(merged)-1]
		if interval.Start <= last.End {
			if interval.End > last.End {
				last.End = interval.End
			}
			continue
		}
		merged = append(merged, interval)
	}
	return merged
}

func loadTimezone(name string) (*time.Location, error) {
	if name == "" || name == "Local" {
		return nil, fmt.Errorf("domain: invalid timezone %q: expected an IANA zone", name)
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("domain: invalid timezone %q: %w", name, err)
	}
	return loc, nil
}

func parseClockMinutes(value string) (int, error) {
	if len(value) != 5 || value[2] != ':' {
		return 0, fmt.Errorf("invalid time %q: expected HH:MM", value)
	}
	hour, err := strconv.Atoi(value[:2])
	if err != nil || hour < 0 || hour > 23 {
		return 0, fmt.Errorf("invalid time %q: expected HH:MM", value)
	}
	minute, err := strconv.Atoi(value[3:])
	if err != nil || minute < 0 || minute > 59 {
		return 0, fmt.Errorf("invalid time %q: expected HH:MM", value)
	}
	return hour*60 + minute, nil
}

func weekdayIndex(day string) (int, bool) {
	switch day {
	case "mon":
		return 0, true
	case "tue":
		return 1, true
	case "wed":
		return 2, true
	case "thu":
		return 3, true
	case "fri":
		return 4, true
	case "sat":
		return 5, true
	case "sun":
		return 6, true
	default:
		return 0, false
	}
}

func modMinutes(value, modulus int) int {
	result := value % modulus
	if result < 0 {
		result += modulus
	}
	return result
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
