package config

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"quotasim/internal/catalog"
)

func TestDefaultQualityPath(t *testing.T) {
	configDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", configDir)

	got, err := DefaultQualityPath()
	if err != nil {
		t.Fatalf("DefaultQualityPath() error: %v", err)
	}
	stdDir, err := os.UserConfigDir()
	if err != nil {
		t.Fatalf("os.UserConfigDir() error: %v", err)
	}
	want := filepath.Join(stdDir, "quotasim", "quality.yaml")
	if got != want {
		t.Errorf("DefaultQualityPath() = %q, want %q", got, want)
	}
	if runtime.GOOS == "linux" {
		wantInjected := filepath.Join(configDir, "quotasim", "quality.yaml")
		if got != wantInjected {
			t.Errorf("DefaultQualityPath() with XDG_CONFIG_HOME = %q, want %q", got, wantInjected)
		}
	}
}

func TestDefaultQualityPathFollowsUserConfigDirForRelativeXDG(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", filepath.Join("relative", "config"))

	got, err := DefaultQualityPath()
	stdDir, stdErr := os.UserConfigDir()
	if (err != nil) != (stdErr != nil) {
		t.Fatalf("DefaultQualityPath() error = %v, os.UserConfigDir() error = %v", err, stdErr)
	}
	if stdErr != nil {
		return
	}
	want := filepath.Join(stdDir, "quotasim", "quality.yaml")
	if got != want {
		t.Errorf("DefaultQualityPath() = %q, want %q", got, want)
	}
}

func TestDefaultQuality(t *testing.T) {
	got := DefaultQuality()
	if err := got.Validate(); err != nil {
		t.Fatalf("DefaultQuality().Validate() error: %v", err)
	}
	if got.Benchmark.ID != "aa-coding-agent" || got.Benchmark.Version != "2.1" {
		t.Errorf("benchmark = %s@%s, want aa-coding-agent@2.1", got.Benchmark.ID, got.Benchmark.Version)
	}
	wantBands := []catalog.Band{
		{ID: "frontier", Min: 55},
		{ID: "strong", Min: 45},
		{ID: "standard", Min: 30},
		{ID: "basic", Min: 0},
	}
	if !reflect.DeepEqual(got.Bands, wantBands) {
		t.Errorf("bands = %+v, want %+v", got.Bands, wantBands)
	}
	if got.Evidence == nil {
		t.Fatal("Evidence map is nil, want non-nil empty map")
	}
	if len(got.Evidence) != 0 {
		t.Errorf("evidence = %v, want empty", got.Evidence)
	}

	// Defaults must be fresh values, not shared mutable state.
	got.Bands[0].Min = 99
	got.Evidence["mutated"] = []catalog.Evidence{{Selected: true}}
	next := DefaultQuality()
	if !reflect.DeepEqual(next.Bands, wantBands) {
		t.Errorf("mutating one DefaultQuality() changed later bands: %+v", next.Bands)
	}
	if len(next.Evidence) != 0 {
		t.Errorf("mutating one DefaultQuality() changed later evidence: %+v", next.Evidence)
	}
	if !reflect.DeepEqual(DefaultQualityBands(), wantBands) {
		t.Errorf("DefaultQualityBands() = %+v, want %+v", DefaultQualityBands(), wantBands)
	}
}
