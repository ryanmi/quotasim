// Package config resolves local quotasim configuration paths and defaults.
package config

import (
	"os"
	"path/filepath"

	"quotasim/internal/catalog"
)

const (
	qualityDirName   = "quotasim"
	qualityFileName  = "quality.yaml"
	benchmarkID      = "aa-coding-agent"
	benchmarkVersion = "2.1"
)

var defaultQualityBands = [...]catalog.Band{
	{ID: "frontier", Min: 55},
	{ID: "strong", Min: 45},
	{ID: "standard", Min: 30},
	{ID: "basic", Min: 0},
}

// DefaultQualityPath returns the default local quality evidence file path,
// <user config dir>/quotasim/quality.yaml. The user config directory follows
// os.UserConfigDir (XDG_CONFIG_HOME on Unix, AppData on Windows).
func DefaultQualityPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, qualityDirName, qualityFileName), nil
}

// DefaultQualityBands returns a fresh copy of the frozen default quality bands.
func DefaultQualityBands() []catalog.Band {
	bands := make([]catalog.Band, len(defaultQualityBands))
	copy(bands, defaultQualityBands[:])
	return bands
}

// DefaultQuality returns the empty quality document used when the default local
// quality file is missing: no evidence (every model unrated), the frozen
// default bands, and the v0.1 benchmark identity. Each call returns a fresh
// value so callers cannot mutate the shared defaults.
func DefaultQuality() *catalog.Quality {
	return &catalog.Quality{
		Benchmark: catalog.Benchmark{
			ID:      benchmarkID,
			Version: benchmarkVersion,
		},
		Bands:    DefaultQualityBands(),
		Evidence: map[string][]catalog.Evidence{},
	}
}
