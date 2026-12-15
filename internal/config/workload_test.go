package config

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"quotasim/internal/catalog"
)

func TestDefaultWorkloadPath(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)
	t.Setenv("HOME", configDir)

	got, err := DefaultWorkloadPath()
	if err != nil {
		t.Fatalf("DefaultWorkloadPath() error: %v", err)
	}
	stdDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() error: %v", err)
	}
	want := filepath.Join(stdDir, "quotasim", "workload.yaml")
	if got != want {
		t.Errorf("DefaultWorkloadPath() = %q, want %q", got, want)
	}
	if runtime.GOOS == "linux" {
		wantInjected := filepath.Join(configDir, "quotasim", "workload.yaml")
		if got != wantInjected {
			t.Errorf("DefaultWorkloadPath() with XDG_CONFIG_HOME = %q, want %q", got, wantInjected)
		}
	}
}

func TestIsValidTimezone(t *testing.T) {
	for _, zone := range []string{"UTC", "America/Vancouver", "Etc/GMT+7", "Asia/Tokyo"} {
		if !IsValidTimezone(zone) {
			t.Errorf("IsValidTimezone(%q) = false, want true", zone)
		}
	}
	for _, zone := range []string{"", "Local", "local", "Not/AZone", "../UTC"} {
		if IsValidTimezone(zone) {
			t.Errorf("IsValidTimezone(%q) = true, want false", zone)
		}
	}
}

func TestSystemTimezone(t *testing.T) {
	t.Run("valid TZ", func(t *testing.T) {
		t.Setenv("TZ", "America/Vancouver")
		got, ok := SystemTimezone()
		if got != "America/Vancouver" || !ok {
			t.Fatalf("SystemTimezone() = (%q, %v), want (America/Vancouver, true)", got, ok)
		}
	})
	for _, raw := range []string{"Not/AZone", "Local", ""} {
		t.Run("fallback "+raw, func(t *testing.T) {
			t.Setenv("TZ", raw)
			got, ok := SystemTimezone()
			if got != "UTC" || ok {
				t.Fatalf("SystemTimezone() = (%q, %v), want (UTC, false)", got, ok)
			}
		})
	}
}

func TestParsePresetAndCounts(t *testing.T) {
	tests := []struct {
		preset     Preset
		wantDaily  int
		wantHard   int
		wantString string
	}{
		{PresetLight, 100, 8, "light"},
		{PresetTypical, 300, 25, "typical"},
		{PresetHeavy, 800, 60, "heavy"},
	}
	for _, tc := range tests {
		parsed, err := ParsePreset(tc.wantString)
		if err != nil {
			t.Fatalf("ParsePreset(%q) error: %v", tc.wantString, err)
		}
		if parsed != tc.preset {
			t.Errorf("ParsePreset(%q) = %q, want %q", tc.wantString, parsed, tc.preset)
		}
		daily, hard, err := PresetCounts(tc.preset)
		if err != nil {
			t.Fatalf("PresetCounts(%q) error: %v", tc.preset, err)
		}
		if daily != tc.wantDaily || hard != tc.wantHard {
			t.Errorf("PresetCounts(%q) = (%d, %d), want (%d, %d)", tc.preset, daily, hard, tc.wantDaily, tc.wantHard)
		}
	}

	_, err := ParsePreset("turbo")
	if err == nil {
		t.Fatal("ParsePreset(turbo) error = nil, want error")
	}
	if !strings.Contains(err.Error(), "light|typical|heavy") {
		t.Errorf("unknown preset error %q does not list light|typical|heavy", err)
	}
	if _, _, err := PresetCounts(Preset("turbo")); err == nil {
		t.Fatal("PresetCounts(turbo) error = nil, want error")
	}
}

func TestNewWorkloadPresetContract(t *testing.T) {
	for _, preset := range []Preset{PresetLight, PresetTypical, PresetHeavy} {
		t.Run(string(preset), func(t *testing.T) {
			w, err := PresetWorkload(preset, "America/Vancouver")
			if err != nil {
				t.Fatalf("PresetWorkload(%q) error: %v", preset, err)
			}
			if w.Peaks != nil {
				t.Fatalf("preset %q peaks = %+v, want nil", preset, w.Peaks)
			}
			data, err := RenderWorkload(w)
			if err != nil {
				t.Fatalf("RenderWorkload error: %v", err)
			}
			loaded, err := catalog.LoadWorkload(data)
			if err != nil {
				t.Fatalf("LoadWorkload(rendered) error: %v\n%s", err, data)
			}

			dailyCount, hardCount, _ := PresetCounts(preset)
			if loaded.Version != 1 {
				t.Errorf("version = %d, want 1", loaded.Version)
			}
			if loaded.TimeProfile.Timezone != "America/Vancouver" {
				t.Errorf("timezone = %q, want America/Vancouver", loaded.TimeProfile.Timezone)
			}
			wantActive := []catalog.ActiveHours{{
				Days:  []string{"mon", "tue", "wed", "thu", "fri"},
				Start: "09:00",
				End:   "18:00",
			}}
			if !reflect.DeepEqual(loaded.TimeProfile.ActiveHours, wantActive) {
				t.Errorf("active_hours = %+v, want %+v", loaded.TimeProfile.ActiveHours, wantActive)
			}
			wantTasks := []catalog.Task{
				{
					Name:         "daily",
					PerMonth:     dailyCount,
					InputTokens:  40000,
					OutputTokens: 6000,
					CacheHitRate: 0.7,
					QualityFloor: "standard",
				},
				{
					Name:         "hard",
					PerMonth:     hardCount,
					InputTokens:  120000,
					OutputTokens: 20000,
					CacheHitRate: 0.5,
					QualityFloor: "strong",
				},
			}
			if !reflect.DeepEqual(loaded.Tasks, wantTasks) {
				t.Errorf("tasks = %+v, want %+v", loaded.Tasks, wantTasks)
			}
			wantQuality := catalog.WorkloadQuality{
				Benchmark:     "aa-coding-agent@2.1",
				AcceptSources: []string{"independent"},
			}
			if !reflect.DeepEqual(loaded.Quality, wantQuality) {
				t.Errorf("quality = %+v, want %+v", loaded.Quality, wantQuality)
			}
			if loaded.Peaks != nil {
				t.Errorf("loaded peaks = %+v, want nil", loaded.Peaks)
			}
			if strings.Contains(string(data), "peaks:") {
				t.Errorf("preset YAML must omit peaks, got:\n%s", data)
			}
		})
	}
}

func TestNewWorkloadTimezoneFallback(t *testing.T) {
	for _, zone := range []string{"", "Local", "Not/AZone"} {
		w, err := NewWorkload(WorkloadSpec{Timezone: zone, DailyPerMonth: 1, HardPerMonth: 1})
		if err != nil {
			t.Fatalf("NewWorkload(%q) error: %v", zone, err)
		}
		if w.TimeProfile.Timezone != "UTC" {
			t.Errorf("timezone %q normalized to %q, want UTC", zone, w.TimeProfile.Timezone)
		}
	}
}

func TestParseNonNegativeInt(t *testing.T) {
	valid := map[string]int{"0": 0, "14": 14, " 7 ": 7, "007": 7}
	for raw, want := range valid {
		got, err := ParseNonNegativeInt(raw)
		if err != nil {
			t.Errorf("ParseNonNegativeInt(%q) error: %v", raw, err)
			continue
		}
		if got != want {
			t.Errorf("ParseNonNegativeInt(%q) = %d, want %d", raw, got, want)
		}
	}
	for _, raw := range []string{"", "-1", "abc", "1.5", "+2", "999999999999999999999999999999"} {
		if _, err := ParseNonNegativeInt(raw); err == nil {
			t.Errorf("ParseNonNegativeInt(%q) error = nil, want error", raw)
		}
	}
}

func TestWizardConversionAndBounds(t *testing.T) {
	w, err := WorkloadFromWizard(WizardAnswers{
		Timezone:        "America/New_York",
		DailyPerWorkday: 14,
		HardPerMonth:    25,
		Peaks: &PeakCounts{
			FiveHoursDaily: 12,
			FiveHoursHard:  2,
			WeekDaily:      90,
			WeekHard:       8,
		},
	})
	if err != nil {
		t.Fatalf("WorkloadFromWizard error: %v", err)
	}
	if w.Tasks[0].PerMonth != 308 {
		t.Errorf("daily per_month = %d, want 308", w.Tasks[0].PerMonth)
	}
	if w.Tasks[1].PerMonth != 25 {
		t.Errorf("hard per_month = %d, want 25", w.Tasks[1].PerMonth)
	}
	if w.Peaks == nil {
		t.Fatal("peaks = nil, want provided peaks")
	}
	if w.Peaks.FiveHours["daily"] != 12 || w.Peaks.FiveHours["hard"] != 2 ||
		w.Peaks.Week["daily"] != 90 || w.Peaks.Week["hard"] != 8 {
		t.Errorf("unexpected peaks: %+v", w.Peaks)
	}
	data, err := RenderWorkload(w)
	if err != nil {
		t.Fatalf("RenderWorkload error: %v", err)
	}
	if _, err := catalog.LoadWorkload(data); err != nil {
		t.Fatalf("LoadWorkload(rendered wizard workload) error: %v\n%s", err, data)
	}

	zero, err := WorkloadFromWizard(WizardAnswers{Timezone: "UTC", DailyPerWorkday: 0, HardPerMonth: 0})
	if err != nil {
		t.Fatalf("zero wizard workload error: %v", err)
	}
	if zero.Tasks[0].PerMonth != 0 || zero.Tasks[1].PerMonth != 0 {
		t.Errorf("zero counts = %d/%d, want 0/0", zero.Tasks[0].PerMonth, zero.Tasks[1].PerMonth)
	}
	if zero.Peaks != nil {
		t.Errorf("zero wizard peaks = %+v, want nil", zero.Peaks)
	}

	if _, err := WorkloadFromWizard(WizardAnswers{DailyPerWorkday: -1}); err == nil {
		t.Error("negative daily per workday error = nil, want error")
	}
	if _, err := WorkloadFromWizard(WizardAnswers{HardPerMonth: -1}); err == nil {
		t.Error("negative hard per month error = nil, want error")
	}
	if _, err := WorkloadFromWizard(WizardAnswers{DailyPerWorkday: math.MaxInt/WorkdaysPerMonth + 1}); err == nil {
		t.Error("overflowing daily per workday error = nil, want error")
	}
	if _, err := MonthlyFromWorkdays(math.MaxInt/WorkdaysPerMonth + 1); err == nil {
		t.Error("MonthlyFromWorkdays overflow error = nil, want error")
	}

	exceed := &PeakCounts{FiveHoursDaily: 1, FiveHoursHard: 1, WeekDaily: 1, WeekHard: 1}
	if _, err := WorkloadFromWizard(WizardAnswers{
		Timezone:        "UTC",
		DailyPerWorkday: 0,
		HardPerMonth:    1,
		Peaks:           exceed,
	}); err == nil {
		t.Error("peaks exceeding per_month error = nil, want error")
	}
	if _, err := WorkloadFromWizard(WizardAnswers{
		Timezone:        "UTC",
		DailyPerWorkday: 1,
		HardPerMonth:    1,
		Peaks:           &PeakCounts{FiveHoursDaily: -1},
	}); err == nil {
		t.Error("negative peak count error = nil, want error")
	}
}

func TestRenderWorkloadCommentedAndStable(t *testing.T) {
	w, err := WorkloadFromWizard(WizardAnswers{
		Timezone:        "America/Vancouver",
		DailyPerWorkday: 2,
		HardPerMonth:    5,
		Peaks: &PeakCounts{
			FiveHoursDaily: 1,
			FiveHoursHard:  1,
			WeekDaily:      2,
			WeekHard:       2,
		},
	})
	if err != nil {
		t.Fatalf("WorkloadFromWizard error: %v", err)
	}
	first, err := RenderWorkload(w)
	if err != nil {
		t.Fatalf("RenderWorkload error: %v", err)
	}
	second, err := RenderWorkload(w)
	if err != nil {
		t.Fatalf("RenderWorkload second call error: %v", err)
	}
	if string(first) != string(second) {
		t.Error("RenderWorkload is not deterministic")
	}
	text := string(first)
	if strings.Count(text, "#") < 5 {
		t.Errorf("expected commented YAML with header and field comments, got:\n%s", text)
	}
	for _, want := range []string{
		"# quotasim workload",
		"timezone: America/Vancouver",
		"active_hours:",
		"quality:",
		"benchmark: aa-coding-agent@2.1",
		"accept_sources: [independent]",
		"per_month: 44",
		"quality_floor: standard",
		"quality_floor: strong",
		"five_hours:",
		"week:",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered YAML missing %q\n%s", want, text)
		}
	}
	order := []string{"version:", "time_profile:", "tasks:", "quality:", "peaks:"}
	last := -1
	for _, field := range order {
		idx := strings.Index(text, field)
		if idx < 0 {
			t.Fatalf("rendered YAML missing field %q", field)
		}
		if idx <= last {
			t.Errorf("field %q out of stable order", field)
		}
		last = idx
	}
	loaded, err := catalog.LoadWorkload(first)
	if err != nil {
		t.Fatalf("LoadWorkload error: %v\n%s", err, first)
	}
	if loaded.Peaks == nil || loaded.Peaks.FiveHours["daily"] != 1 || loaded.Peaks.Week["hard"] != 2 {
		t.Errorf("loaded peaks = %+v, want five_hours.daily=1 week.hard=2", loaded.Peaks)
	}
	if _, err := RenderWorkload(nil); err == nil {
		t.Error("RenderWorkload(nil) error = nil, want error")
	}
}

func TestSaveWorkloadAtomicAndOverwriteRules(t *testing.T) {
	base := t.TempDir()
	path := filepath.Join(base, "nested", "quotasim", "workload.yaml")
	w, err := PresetWorkload(PresetLight, "UTC")
	if err != nil {
		t.Fatalf("PresetWorkload error: %v", err)
	}

	if err := SaveWorkload(path, w, false); err != nil {
		t.Fatalf("SaveWorkload new file error: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat written workload: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("workload permissions = %o, want 644", info.Mode().Perm())
	}
	firstContent, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read written workload: %v", err)
	}
	loaded, err := catalog.LoadWorkload(firstContent)
	if err != nil {
		t.Fatalf("LoadWorkload(written) error: %v", err)
	}
	if loaded.Tasks[0].PerMonth != 100 || loaded.Tasks[1].PerMonth != 8 {
		t.Errorf("light counts = %d/%d, want 100/8", loaded.Tasks[0].PerMonth, loaded.Tasks[1].PerMonth)
	}
	assertNoTempFiles(t, filepath.Dir(path))

	// Refuses overwrite without force and preserves original content.
	if err := SaveWorkload(path, w, false); !errors.Is(err, ErrWorkloadExists) {
		t.Fatalf("SaveWorkload existing without force error = %v, want ErrWorkloadExists", err)
	}
	afterRefuse, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read after refused overwrite: %v", err)
	}
	if string(afterRefuse) != string(firstContent) {
		t.Error("refused overwrite modified existing file")
	}

	// Force replaces atomically and keeps 0644.
	heavy, err := PresetWorkload(PresetHeavy, "America/Vancouver")
	if err != nil {
		t.Fatalf("PresetWorkload heavy error: %v", err)
	}
	if err := SaveWorkload(path, heavy, true); err != nil {
		t.Fatalf("SaveWorkload force error: %v", err)
	}
	info, err = os.Stat(path)
	if err != nil {
		t.Fatalf("stat replaced workload: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Errorf("replaced workload permissions = %o, want 644", info.Mode().Perm())
	}
	replacedContent, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read replaced workload: %v", err)
	}
	loaded, err = catalog.LoadWorkload(replacedContent)
	if err != nil {
		t.Fatalf("LoadWorkload(replaced) error: %v", err)
	}
	if loaded.Tasks[0].PerMonth != 800 || loaded.Tasks[1].PerMonth != 60 {
		t.Errorf("heavy counts = %d/%d, want 800/60", loaded.Tasks[0].PerMonth, loaded.Tasks[1].PerMonth)
	}
	assertNoTempFiles(t, filepath.Dir(path))
}

func TestSaveWorkloadValidationFailurePreservesExistingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workload.yaml")
	const oldContent = "keep: me\n"
	if err := os.WriteFile(path, []byte(oldContent), 0o644); err != nil {
		t.Fatalf("write existing file: %v", err)
	}

	invalid, err := PresetWorkload(PresetLight, "UTC")
	if err != nil {
		t.Fatalf("PresetWorkload error: %v", err)
	}
	invalid.Tasks[0].PerMonth = -1
	if err := SaveWorkload(path, invalid, true); err == nil {
		t.Fatal("SaveWorkload invalid workload error = nil, want error")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read preserved file: %v", err)
	}
	if string(got) != oldContent {
		t.Errorf("existing file content = %q, want %q", got, oldContent)
	}
	assertNoTempFiles(t, dir)
}

func TestAtomicWriteRenameFailureCleansTempAndPreservesOld(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "workload.yaml")
	const oldContent = "old-file\n"
	if err := os.WriteFile(path, []byte(oldContent), 0o644); err != nil {
		t.Fatalf("write old file: %v", err)
	}

	renameErr := errors.New("simulated rename failure")
	err := atomicWriteFileWithRename(path, []byte("new-file\n"), 0o644, func(src, dst string) error {
		return renameErr
	})
	if !errors.Is(err, renameErr) {
		t.Fatalf("atomicWriteFileWithRename error = %v, want rename failure", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read old file: %v", err)
	}
	if string(got) != oldContent {
		t.Errorf("old file changed to %q, want %q", got, oldContent)
	}
	assertNoTempFiles(t, dir)
}

func assertNoTempFiles(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".tmp-") {
			t.Errorf("leftover temporary file %q in %s", entry.Name(), dir)
		}
	}
}
