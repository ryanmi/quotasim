package config

import (
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"quotasim/internal/catalog"
)

const (
	workloadFileName = "workload.yaml"

	// WorkloadVersion is the only workload schema version in v0.1.
	WorkloadVersion = 1
	// WorkloadBenchmark is the single quality benchmark contract in v0.1.
	WorkloadBenchmark = "aa-coding-agent@2.1"
	// WorkdaysPerMonth is the documented conversion used by the init wizard.
	WorkdaysPerMonth = 22

	// WizardDefaultDailyPerWorkday is the default answer for daily tasks per workday.
	WizardDefaultDailyPerWorkday = 14
	// WizardDefaultHardPerMonth is the default answer for hard tasks per month.
	WizardDefaultHardPerMonth = 25

	dailyInputTokens  = 40000
	dailyOutputTokens = 6000
	dailyCacheHitRate = 0.7
	dailyQualityFloor = "standard"

	hardInputTokens  = 120000
	hardOutputTokens = 20000
	hardCacheHitRate = 0.5
	hardQualityFloor = "strong"
)

// Preset names a named starter workload.
type Preset string

// Supported workload presets.
const (
	PresetLight   Preset = "light"
	PresetTypical Preset = "typical"
	PresetHeavy   Preset = "heavy"
)

// ErrWorkloadExists reports that the target workload path already exists and
// overwrite was not requested.
var ErrWorkloadExists = errors.New("workload file already exists")

// DefaultWorkloadPath returns the default local workload file path,
// <user config dir>/quotasim/workload.yaml. The user config directory follows
// os.UserConfigDir (XDG_CONFIG_HOME on Unix, AppData on Windows).
func DefaultWorkloadPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, qualityDirName, workloadFileName), nil
}

// ParsePreset validates a preset name and returns the typed preset.
func ParsePreset(value string) (Preset, error) {
	switch Preset(value) {
	case PresetLight:
		return PresetLight, nil
	case PresetTypical:
		return PresetTypical, nil
	case PresetHeavy:
		return PresetHeavy, nil
	default:
		return "", fmt.Errorf("unknown preset %q: choose one of light|typical|heavy", value)
	}
}

// PresetCounts returns the monthly daily/hard task counts for a preset.
func PresetCounts(preset Preset) (daily, hard int, err error) {
	switch preset {
	case PresetLight:
		return 100, 8, nil
	case PresetTypical:
		return 300, 25, nil
	case PresetHeavy:
		return 800, 60, nil
	default:
		return 0, 0, fmt.Errorf("unknown preset %q: choose one of light|typical|heavy", preset)
	}
}

// PeakCounts holds the optional wizard peak scenario counts.
type PeakCounts struct {
	FiveHoursDaily int
	FiveHoursHard  int
	WeekDaily      int
	WeekHard       int
}

// WorkloadSpec is the data needed to construct a workload document.
type WorkloadSpec struct {
	Timezone      string
	DailyPerMonth int
	HardPerMonth  int
	Peaks         *PeakCounts
}

// WizardAnswers holds the raw answers collected by the init wizard. Daily is
// per workday and is converted to a monthly count with WorkdaysPerMonth.
type WizardAnswers struct {
	Timezone        string
	DailyPerWorkday int
	HardPerMonth    int
	Peaks           *PeakCounts
}

// IsValidTimezone reports whether name is a valid IANA timezone identifier.
// Empty names and "Local" are rejected.
func IsValidTimezone(name string) bool {
	if name == "" || name == "Local" {
		return false
	}
	loc, err := time.LoadLocation(name)
	return err == nil && loc != nil
}

// NormalizeTimezone returns name when it is a valid IANA zone, otherwise "UTC".
func NormalizeTimezone(name string) string {
	if IsValidTimezone(name) {
		return name
	}
	return "UTC"
}

// SystemTimezone resolves the system timezone to a valid IANA zone. The second
// result reports whether the system timezone was valid; when it is not, the
// first result is "UTC". TZ is honored when set; otherwise time.Local's name is
// checked. Empty values and "Local" are treated as invalid.
func SystemTimezone() (string, bool) {
	if tz, ok := os.LookupEnv("TZ"); ok {
		if IsValidTimezone(tz) {
			return tz, true
		}
		return "UTC", false
	}
	name := time.Local.String()
	if IsValidTimezone(name) {
		return name, true
	}
	return "UTC", false
}

// MonthlyFromWorkdays converts a per-workday count to a monthly count using
// the exact 22-workdays/month convention, rejecting overflow.
func MonthlyFromWorkdays(perWorkday int) (int, error) {
	if perWorkday < 0 {
		return 0, errors.New("daily tasks per workday must be >= 0")
	}
	if perWorkday > math.MaxInt/WorkdaysPerMonth {
		return 0, errors.New("daily tasks per workday is too large")
	}
	return perWorkday * WorkdaysPerMonth, nil
}

// ParseNonNegativeInt parses a decimal non-negative integer answer.
func ParseNonNegativeInt(raw string) (int, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, errors.New("expected a non-negative integer")
	}
	if strings.HasPrefix(s, "-") {
		return 0, fmt.Errorf("expected a non-negative integer, got %q", s)
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, fmt.Errorf("expected a non-negative integer, got %q", s)
		}
	}
	value, err := strconv.Atoi(s)
	if err != nil {
		return 0, fmt.Errorf("integer %q is out of range", s)
	}
	return value, nil
}

// NewWorkload constructs a workload document from a spec. Invalid or empty
// timezones fall back to UTC. Peaks are omitted when spec.Peaks is nil.
func NewWorkload(spec WorkloadSpec) (*catalog.Workload, error) {
	if spec.DailyPerMonth < 0 {
		return nil, errors.New("daily per_month must be >= 0")
	}
	if spec.HardPerMonth < 0 {
		return nil, errors.New("hard per_month must be >= 0")
	}
	if spec.Peaks != nil {
		if err := validatePeakCounts(*spec.Peaks, spec.DailyPerMonth, spec.HardPerMonth); err != nil {
			return nil, err
		}
	}

	workload := &catalog.Workload{
		Version: WorkloadVersion,
		TimeProfile: catalog.TimeProfile{
			Timezone: NormalizeTimezone(spec.Timezone),
			ActiveHours: []catalog.ActiveHours{{
				Days:  []string{"mon", "tue", "wed", "thu", "fri"},
				Start: "09:00",
				End:   "18:00",
			}},
		},
		Tasks: []catalog.Task{
			{
				Name:         "daily",
				PerMonth:     spec.DailyPerMonth,
				InputTokens:  dailyInputTokens,
				OutputTokens: dailyOutputTokens,
				CacheHitRate: dailyCacheHitRate,
				QualityFloor: dailyQualityFloor,
			},
			{
				Name:         "hard",
				PerMonth:     spec.HardPerMonth,
				InputTokens:  hardInputTokens,
				OutputTokens: hardOutputTokens,
				CacheHitRate: hardCacheHitRate,
				QualityFloor: hardQualityFloor,
			},
		},
		Quality: catalog.WorkloadQuality{
			Benchmark:     WorkloadBenchmark,
			AcceptSources: []string{"independent"},
		},
	}

	if spec.Peaks != nil {
		workload.Peaks = &catalog.Peaks{
			FiveHours: map[string]int{
				"daily": spec.Peaks.FiveHoursDaily,
				"hard":  spec.Peaks.FiveHoursHard,
			},
			Week: map[string]int{
				"daily": spec.Peaks.WeekDaily,
				"hard":  spec.Peaks.WeekHard,
			},
		}
	}
	return workload, nil
}

// PresetWorkload constructs a workload document for a named preset using the
// supplied timezone (normalized to UTC when invalid) and no peaks.
func PresetWorkload(preset Preset, timezone string) (*catalog.Workload, error) {
	daily, hard, err := PresetCounts(preset)
	if err != nil {
		return nil, err
	}
	return NewWorkload(WorkloadSpec{
		Timezone:      timezone,
		DailyPerMonth: daily,
		HardPerMonth:  hard,
	})
}

// WorkloadFromWizard converts wizard answers into a workload document. Daily
// is multiplied by 22 exactly; peaks must be non-negative and not exceed the
// corresponding monthly counts.
func WorkloadFromWizard(answers WizardAnswers) (*catalog.Workload, error) {
	dailyPerMonth, err := MonthlyFromWorkdays(answers.DailyPerWorkday)
	if err != nil {
		return nil, err
	}
	if answers.HardPerMonth < 0 {
		return nil, errors.New("hard tasks per month must be >= 0")
	}
	return NewWorkload(WorkloadSpec{
		Timezone:      answers.Timezone,
		DailyPerMonth: dailyPerMonth,
		HardPerMonth:  answers.HardPerMonth,
		Peaks:         answers.Peaks,
	})
}

func validatePeakCounts(peaks PeakCounts, dailyPerMonth, hardPerMonth int) error {
	checks := []struct {
		name  string
		count int
		limit int
	}{
		{"peaks.five_hours.daily", peaks.FiveHoursDaily, dailyPerMonth},
		{"peaks.five_hours.hard", peaks.FiveHoursHard, hardPerMonth},
		{"peaks.week.daily", peaks.WeekDaily, dailyPerMonth},
		{"peaks.week.hard", peaks.WeekHard, hardPerMonth},
	}
	for _, check := range checks {
		if check.count < 0 {
			return fmt.Errorf("%s: count must be >= 0", check.name)
		}
		if check.count > check.limit {
			return fmt.Errorf("%s: count %d exceeds per_month %d", check.name, check.count, check.limit)
		}
	}
	return nil
}

// RenderWorkload renders a stable, commented workload YAML document. Field
// order and comments are fixed and contain no timestamps or random content.
func RenderWorkload(w *catalog.Workload) ([]byte, error) {
	if w == nil {
		return nil, errors.New("workload is nil")
	}
	var b strings.Builder
	b.WriteString("# quotasim workload — generated by `quotasim init`.\n")
	b.WriteString("# Review counts, token profiles, and active hours before running compare.\n")
	b.WriteString("version: 1\n\n")

	b.WriteString("time_profile:\n")
	b.WriteString("  # IANA timezone used to project active hours into UTC.\n")
	fmt.Fprintf(&b, "  timezone: %s\n", yamlScalar(w.TimeProfile.Timezone))
	b.WriteString("  active_hours:\n")
	b.WriteString("    # Local weekly active intervals; start is inclusive, end is exclusive.\n")
	for _, active := range w.TimeProfile.ActiveHours {
		fmt.Fprintf(&b, "    - days: [%s]\n", strings.Join(active.Days, ", "))
		fmt.Fprintf(&b, "      start: %q\n", active.Start)
		fmt.Fprintf(&b, "      end: %q\n", active.End)
	}
	b.WriteString("\n")

	b.WriteString("tasks:\n")
	for _, task := range w.Tasks {
		switch task.Name {
		case "daily":
			b.WriteString("  # Routine daily work; adjust per_month to match your volume.\n")
		case "hard":
			b.WriteString("  # Difficult work; quality_floor strong excludes weaker models.\n")
		}
		fmt.Fprintf(&b, "  - name: %s\n", yamlScalar(task.Name))
		fmt.Fprintf(&b, "    per_month: %d\n", task.PerMonth)
		fmt.Fprintf(&b, "    input_tokens: %d\n", task.InputTokens)
		fmt.Fprintf(&b, "    output_tokens: %d\n", task.OutputTokens)
		fmt.Fprintf(&b, "    cache_hit_rate: %s\n", strconv.FormatFloat(task.CacheHitRate, 'f', -1, 64))
		fmt.Fprintf(&b, "    quality_floor: %s\n", yamlScalar(task.QualityFloor))
	}
	b.WriteString("\n")

	b.WriteString("quality:\n")
	b.WriteString("  # Benchmark contract for user-supplied local quality evidence.\n")
	fmt.Fprintf(&b, "  benchmark: %s\n", yamlScalar(w.Quality.Benchmark))
	fmt.Fprintf(&b, "  accept_sources: [%s]\n", strings.Join(w.Quality.AcceptSources, ", "))

	if w.Peaks != nil {
		b.WriteString("\n")
		b.WriteString("# Optional peak scenario used to check the 5-hour and weekly limits.\n")
		b.WriteString("# Counts are per task and must not exceed each task's per_month.\n")
		b.WriteString("peaks:\n")
		b.WriteString("  five_hours:\n")
		writePeakCounts(&b, w.Tasks, w.Peaks.FiveHours)
		b.WriteString("  week:\n")
		writePeakCounts(&b, w.Tasks, w.Peaks.Week)
	}
	return []byte(b.String()), nil
}

func writePeakCounts(b *strings.Builder, tasks []catalog.Task, counts map[string]int) {
	for _, task := range tasks {
		fmt.Fprintf(b, "    %s: %d\n", yamlScalar(task.Name), counts[task.Name])
	}
}

func yamlScalar(value string) string {
	if value == "" {
		return `""`
	}
	for i, r := range value {
		if !isYAMLScalarRune(r) || (i == 0 && (r == '-' || r == '?' || r == ':')) {
			return strconv.Quote(value)
		}
	}
	return value
}

func isYAMLScalarRune(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z':
		return true
	case r >= 'A' && r <= 'Z':
		return true
	case r >= '0' && r <= '9':
		return true
	}
	switch r {
	case '/', '_', '-', '+', '.', '@':
		return true
	default:
		return false
	}
}

// SaveWorkload renders w as YAML, validates it through catalog.LoadWorkload,
// and atomically writes it to path. Unless force is true, an existing target
// is refused without modifying it. Validation or write failures leave any
// existing target file untouched and clean up temporary files.
func SaveWorkload(path string, w *catalog.Workload, force bool) error {
	data, err := RenderWorkload(w)
	if err != nil {
		return err
	}
	if _, err := catalog.LoadWorkload(data); err != nil {
		return fmt.Errorf("validate generated workload: %w", err)
	}
	return writeWorkloadFile(path, data, force)
}

func writeWorkloadFile(path string, data []byte, force bool) error {
	if !force {
		if _, err := os.Stat(path); err == nil {
			return fmt.Errorf("%w: %s (use --force to overwrite)", ErrWorkloadExists, path)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat workload target %s: %w", path, err)
		}
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create workload directory %s: %w", dir, err)
	}
	return atomicWriteFile(path, data, 0o644)
}

func atomicWriteFile(path string, data []byte, mode os.FileMode) error {
	return atomicWriteFileWithRename(path, data, mode, os.Rename)
}

func atomicWriteFileWithRename(
	path string,
	data []byte,
	mode os.FileMode,
	rename func(string, string) error,
) error {
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	f, err := os.CreateTemp(dir, "."+base+".tmp-*")
	if err != nil {
		return fmt.Errorf("create temporary workload file: %w", err)
	}
	tmp := f.Name()
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(tmp)
	}

	if _, err := f.Write(data); err != nil {
		cleanup()
		return fmt.Errorf("write temporary workload file: %w", err)
	}
	if err := f.Chmod(mode); err != nil {
		cleanup()
		return fmt.Errorf("chmod temporary workload file: %w", err)
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("close temporary workload file: %w", err)
	}
	if err := rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("replace workload file %s: %w", path, err)
	}
	return nil
}
