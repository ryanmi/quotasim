package catalog

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
)

const (
	requiredBenchmarkID       = "aa-coding-agent"
	requiredBenchmarkVersion  = "2.1"
	requiredWorkloadBenchmark = requiredBenchmarkID + "@" + requiredBenchmarkVersion
)

// Validate applies business bounds to a plans document.
func (p *Plans) Validate() error {
	if p == nil {
		return errors.New("plans document is nil")
	}
	if len(p.Plans) == 0 {
		return errors.New("plans must contain at least one plan")
	}
	seen := make(map[string]bool, len(p.Plans))
	for i, plan := range p.Plans {
		if plan.ID == "" {
			return fmt.Errorf("plan %d: id is required", i)
		}
		if seen[plan.ID] {
			return fmt.Errorf("plan %q: duplicate id", plan.ID)
		}
		seen[plan.ID] = true
		if plan.PriceUSDMonth < 0 {
			return fmt.Errorf("plan %q: price_usd_month must be >= 0", plan.ID)
		}
		if plan.Meter != nil {
			if len(plan.Meter.Limits) == 0 {
				return fmt.Errorf("plan %q: meter.limits must not be empty", plan.ID)
			}
			for j, limit := range plan.Meter.Limits {
				if limit.LimitPct <= 0 || limit.LimitPct > 100 {
					return fmt.Errorf("plan %q: meter limit %d: limit_pct must be in (0,100]", plan.ID, j)
				}
			}
		}
	}
	return nil
}

// Validate applies business bounds to a models document.
func (m *Models) Validate() error {
	if m == nil {
		return errors.New("models document is nil")
	}
	if len(m.Models) == 0 {
		return errors.New("models must contain at least one model")
	}
	seen := make(map[string]bool, len(m.Models))
	for i, model := range m.Models {
		if model.ID == "" {
			return fmt.Errorf("model %d: id is required", i)
		}
		if seen[model.ID] {
			return fmt.Errorf("model %q: duplicate id", model.ID)
		}
		seen[model.ID] = true
		if model.Context < 0 {
			return fmt.Errorf("model %q: context must be >= 0", model.ID)
		}
	}
	return nil
}

// Validate applies business bounds to an offerings document.
func (o *Offerings) Validate() error {
	if o == nil {
		return errors.New("offerings document is nil")
	}
	if len(o.Offerings) == 0 {
		return errors.New("offerings must contain at least one offering")
	}
	seen := make(map[string]bool, len(o.Offerings))
	for i, offering := range o.Offerings {
		if offering.ID == "" {
			return fmt.Errorf("offering %d: id is required", i)
		}
		if seen[offering.ID] {
			return fmt.Errorf("offering %q: duplicate id", offering.ID)
		}
		seen[offering.ID] = true
		if err := validatePriceSchedule(offering.PriceSchedule); err != nil {
			return fmt.Errorf("offering %q: %w", offering.ID, err)
		}
		if offering.AllowanceUSD != nil && *offering.AllowanceUSD <= 0 {
			return fmt.Errorf("offering %q: metered allowance_usd must be > 0", offering.ID)
		}
	}
	return nil
}

func validatePriceSchedule(ps PriceSchedule) error {
	if ps.Base.Input < 0 {
		return errors.New("base input price must be >= 0")
	}
	if ps.Base.CacheRead != nil && *ps.Base.CacheRead < 0 {
		return errors.New("base cache_read price must be >= 0")
	}
	if ps.Base.Output < 0 {
		return errors.New("base output price must be >= 0")
	}

	type weekInterval struct {
		start int
		end   int
	}
	var intervals []weekInterval
	for i, window := range ps.Windows {
		if window.Multiplier <= 0 {
			return fmt.Errorf("price window %d: multiplier must be > 0", i)
		}
		if len(window.Days) == 0 {
			return fmt.Errorf("price window %d: days must not be empty", i)
		}
		start, err := parseClock(window.Start)
		if err != nil {
			return fmt.Errorf("price window %d: %w", i, err)
		}
		end, err := parseClock(window.End)
		if err != nil {
			return fmt.Errorf("price window %d: %w", i, err)
		}
		if start == end {
			return fmt.Errorf("price window %d: duration must be > 0", i)
		}
		for _, day := range window.Days {
			dayIdx, ok := dayIndex(day)
			if !ok {
				return fmt.Errorf("price window %d: unknown day %q", i, day)
			}
			if start < end {
				intervals = append(intervals, weekInterval{start: dayIdx*1440 + start, end: dayIdx*1440 + end})
				continue
			}
			// Window crosses midnight into the next day.
			intervals = append(intervals, weekInterval{start: dayIdx*1440 + start, end: (dayIdx + 1) * 1440})
			if dayIdx == 6 {
				intervals = append(intervals, weekInterval{start: 0, end: end})
			} else {
				intervals = append(intervals, weekInterval{start: (dayIdx + 1) * 1440, end: (dayIdx+1)*1440 + end})
			}
		}
	}

	sort.Slice(intervals, func(i, j int) bool {
		if intervals[i].start == intervals[j].start {
			return intervals[i].end < intervals[j].end
		}
		return intervals[i].start < intervals[j].start
	})
	maxEnd := -1
	for _, interval := range intervals {
		if interval.start < maxEnd {
			return errors.New("price windows must not overlap")
		}
		if interval.end > maxEnd {
			maxEnd = interval.end
		}
	}
	return nil
}

// Validate applies business bounds to a quality document.
func (q *Quality) Validate() error {
	if q == nil {
		return errors.New("quality document is nil")
	}
	if q.Benchmark.ID != requiredBenchmarkID || q.Benchmark.Version != requiredBenchmarkVersion {
		return fmt.Errorf(
			"unsupported quality benchmark %s@%s; v0.1 requires %s",
			q.Benchmark.ID, q.Benchmark.Version, requiredWorkloadBenchmark,
		)
	}
	if len(q.Bands) == 0 {
		return errors.New("quality bands must not be empty")
	}
	seenBands := make(map[string]bool, len(q.Bands))
	for i, band := range q.Bands {
		if band.ID == "" {
			return fmt.Errorf("quality band %d: id is required", i)
		}
		if seenBands[band.ID] {
			return fmt.Errorf("quality band %q: duplicate id", band.ID)
		}
		seenBands[band.ID] = true
		if band.Min < 0 || band.Min > 100 {
			return fmt.Errorf("quality band %q: min score %v out of range [0,100]", band.ID, band.Min)
		}
		if i > 0 && band.Min >= q.Bands[i-1].Min {
			return errors.New("quality bands must be ordered by strictly descending min")
		}
	}
	if q.Bands[len(q.Bands)-1].Min != 0 {
		return errors.New("quality bands must be gapless and cover 0..100 (last band min must be 0)")
	}

	for model, records := range q.Evidence {
		if len(records) == 0 {
			return fmt.Errorf("quality evidence %q: must contain at least one record", model)
		}
		selected := 0
		for i, evidence := range records {
			if evidence.Score < 0 || evidence.Score > 100 {
				return fmt.Errorf("quality evidence %q[%d]: score %v out of range [0,100]", model, i, evidence.Score)
			}
			if evidence.Selected {
				selected++
			}
		}
		if selected != 1 {
			return fmt.Errorf("quality evidence %q: exactly one selected record required, got %d", model, selected)
		}
	}
	return nil
}

// Validate applies business bounds to a workload document.
func (w *Workload) Validate() error {
	if w == nil {
		return errors.New("workload document is nil")
	}
	if w.Quality.Benchmark != requiredWorkloadBenchmark {
		return fmt.Errorf(
			"unsupported workload benchmark %q; v0.1 requires %s",
			w.Quality.Benchmark, requiredWorkloadBenchmark,
		)
	}
	if len(w.TimeProfile.ActiveHours) == 0 {
		return errors.New("time_profile.active_hours must not be empty")
	}
	for i, active := range w.TimeProfile.ActiveHours {
		if len(active.Days) == 0 {
			return fmt.Errorf("active interval %d: days must not be empty", i)
		}
		for _, day := range active.Days {
			if _, ok := dayIndex(day); !ok {
				return fmt.Errorf("active interval %d: unknown day %q", i, day)
			}
		}
		start, err := parseClock(active.Start)
		if err != nil {
			return fmt.Errorf("active interval %d: %w", i, err)
		}
		end, err := parseClock(active.End)
		if err != nil {
			return fmt.Errorf("active interval %d: %w", i, err)
		}
		if start == end {
			return fmt.Errorf("active interval %d: duration must be > 0", i)
		}
	}

	if len(w.Tasks) == 0 {
		return errors.New("tasks must contain at least one task")
	}
	tasksByName := make(map[string]Task, len(w.Tasks))
	for i, task := range w.Tasks {
		if task.Name == "" {
			return fmt.Errorf("task %d: name is required", i)
		}
		if _, exists := tasksByName[task.Name]; exists {
			return fmt.Errorf("task %q: duplicate name", task.Name)
		}
		if task.PerMonth < 0 {
			return fmt.Errorf("task %q: per_month must be >= 0", task.Name)
		}
		if task.InputTokens < 0 {
			return fmt.Errorf("task %q: input_tokens must be >= 0", task.Name)
		}
		if task.OutputTokens < 0 {
			return fmt.Errorf("task %q: output_tokens must be >= 0", task.Name)
		}
		if task.CacheHitRate < 0 || task.CacheHitRate > 1 {
			return fmt.Errorf("task %q: cache_hit_rate must be in [0,1]", task.Name)
		}
		tasksByName[task.Name] = task
	}

	if w.Peaks != nil {
		taskNames := make([]string, 0, len(w.Tasks))
		for _, task := range w.Tasks {
			taskNames = append(taskNames, task.Name)
		}
		sort.Strings(taskNames)
		availableTasks := strings.Join(taskNames, ", ")

		windows := []struct {
			name   string
			counts map[string]int
		}{
			{name: "five_hours", counts: w.Peaks.FiveHours},
			{name: "week", counts: w.Peaks.Week},
		}
		for _, window := range windows {
			for taskName, count := range window.counts {
				task, ok := tasksByName[taskName]
				if !ok {
					return fmt.Errorf("peaks.%s: unknown task %q; available tasks: %s",
						window.name, taskName, availableTasks)
				}
				if count < 0 {
					return fmt.Errorf("peaks.%s.%s: count must be >= 0", window.name, taskName)
				}
				if count > task.PerMonth {
					return fmt.Errorf(
						"peaks.%s.%s: count %d exceeds per_month %d",
						window.name, taskName, count, task.PerMonth,
					)
				}
			}
		}
	}
	return nil
}

func parseClock(value string) (int, error) {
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

func dayIndex(day string) (int, bool) {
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
