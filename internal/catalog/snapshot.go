package catalog

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"

	embeddedcatalog "quotasim/catalog"
)

// Catalog snapshot file names. Each file is loaded and validated separately;
// Go/Go Plus and Console offerings are then combined into one offerings list.
const (
	PlansFile            = "plans.yaml"
	ModelsFile           = "models.yaml"
	GoOfferingsFile      = "offerings.go.yaml"
	ConsoleOfferingsFile = "offerings.console.yaml"
)

// Snapshot is a complete validated catalog snapshot: plans, models, and all
// offerings from both offerings files.
type Snapshot struct {
	Plans     *Plans
	Models    *Models
	Offerings *Offerings
}

// LoadEmbeddedSnapshot loads and validates the catalog snapshot embedded in
// the binary.
func LoadEmbeddedSnapshot() (*Snapshot, error) {
	return loadSnapshotFS(embeddedcatalog.FS(), "embedded catalog")
}

// LoadSnapshotDir loads and validates a catalog snapshot from dir, overriding
// the embedded snapshot. All four catalog YAML files must exist in dir.
func LoadSnapshotDir(dir string) (*Snapshot, error) {
	if dir == "" {
		return nil, errors.New("catalog directory must not be empty")
	}
	return loadSnapshotFS(os.DirFS(dir), dir)
}

// LoadSnapshotFS loads and validates a catalog snapshot from any filesystem
// containing the four catalog YAML files.
func LoadSnapshotFS(fsys fs.FS, source string) (*Snapshot, error) {
	if fsys == nil {
		return nil, errors.New("catalog filesystem must not be nil")
	}
	if source == "" {
		source = "catalog filesystem"
	}
	return loadSnapshotFS(fsys, source)
}

func loadSnapshotFS(fsys fs.FS, source string) (*Snapshot, error) {
	read := func(name string) ([]byte, error) {
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, fmt.Errorf("%s: read %s: %w", source, name, err)
		}
		return data, nil
	}

	plansData, err := read(PlansFile)
	if err != nil {
		return nil, err
	}
	plans, err := LoadPlans(plansData)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}

	modelsData, err := read(ModelsFile)
	if err != nil {
		return nil, err
	}
	models, err := LoadModels(modelsData)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}

	goData, err := read(GoOfferingsFile)
	if err != nil {
		return nil, err
	}
	goOfferings, err := LoadOfferings(goData)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", source, GoOfferingsFile, err)
	}

	consoleData, err := read(ConsoleOfferingsFile)
	if err != nil {
		return nil, err
	}
	consoleOfferings, err := LoadOfferings(consoleData)
	if err != nil {
		return nil, fmt.Errorf("%s: %s: %w", source, ConsoleOfferingsFile, err)
	}

	combined := &Offerings{
		Offerings: make([]Offering, 0, len(goOfferings.Offerings)+len(consoleOfferings.Offerings)),
	}
	combined.Offerings = append(combined.Offerings, goOfferings.Offerings...)
	combined.Offerings = append(combined.Offerings, consoleOfferings.Offerings...)
	if err := combined.Validate(); err != nil {
		return nil, fmt.Errorf("%s: combined offerings: business validation failed: %w", source, err)
	}

	snapshot := &Snapshot{
		Plans:     plans,
		Models:    models,
		Offerings: combined,
	}
	if err := snapshot.Validate(); err != nil {
		return nil, fmt.Errorf("%s: business validation failed: %w", source, err)
	}
	return snapshot, nil
}

// Validate applies snapshot-wide business checks in addition to the
// per-document validation: offering references must resolve and PAYG offerings
// must be unmetered.
func (s *Snapshot) Validate() error {
	if s == nil {
		return errors.New("catalog snapshot is nil")
	}
	if s.Plans == nil {
		return errors.New("catalog snapshot plans is nil")
	}
	if s.Models == nil {
		return errors.New("catalog snapshot models is nil")
	}
	if s.Offerings == nil {
		return errors.New("catalog snapshot offerings is nil")
	}
	if err := s.Plans.Validate(); err != nil {
		return fmt.Errorf("plans: %w", err)
	}
	if err := s.Models.Validate(); err != nil {
		return fmt.Errorf("models: %w", err)
	}
	if err := s.Offerings.Validate(); err != nil {
		return fmt.Errorf("offerings: %w", err)
	}

	plansByID := make(map[string]Plan, len(s.Plans.Plans))
	planIDs := make([]string, 0, len(s.Plans.Plans))
	for _, plan := range s.Plans.Plans {
		plansByID[plan.ID] = plan
		planIDs = append(planIDs, plan.ID)
	}
	sort.Strings(planIDs)
	availablePlans := strings.Join(planIDs, ", ")

	modelsByID := make(map[string]Model, len(s.Models.Models))
	modelIDs := make([]string, 0, len(s.Models.Models))
	for _, model := range s.Models.Models {
		modelsByID[model.ID] = model
		modelIDs = append(modelIDs, model.ID)
	}
	sort.Strings(modelIDs)
	availableModels := strings.Join(modelIDs, ", ")

	for _, offering := range s.Offerings.Offerings {
		plan, ok := plansByID[offering.Plan]
		if !ok {
			return fmt.Errorf("offering %q: unknown plan %q; available plans: %s",
				offering.ID, offering.Plan, availablePlans)
		}
		if _, ok := modelsByID[offering.Model]; !ok {
			return fmt.Errorf("offering %q: unknown model %q; available models: %s",
				offering.ID, offering.Model, availableModels)
		}
		if plan.Meter == nil && offering.AllowanceUSD != nil {
			return fmt.Errorf("offering %q: PAYG plan %q must have allowance_usd null", offering.ID, plan.ID)
		}
	}
	return nil
}
