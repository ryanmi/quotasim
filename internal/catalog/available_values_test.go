package catalog

import "testing"

func TestSnapshotValidateUnknownReferencesListAvailableValues(t *testing.T) {
	fixturePlans := loadFixturePlans(t)
	fixtureModels := loadFixtureModels(t)
	fixtureOfferings := loadFixtureOfferings(t)

	planZeta := fixturePlans.Plans[0]
	planZeta.ID = "zeta"
	planAlpha := fixturePlans.Plans[1]
	planAlpha.ID = "alpha"
	// Deliberately declared out of lexical order (zeta before alpha).
	plans := &Plans{Plans: []Plan{planZeta, planAlpha}}

	modelZeta := fixtureModels.Models[0]
	modelZeta.ID = "model-zeta"
	modelAlpha := fixtureModels.Models[1]
	modelAlpha.ID = "model-alpha"
	models := &Models{Models: []Model{modelZeta, modelAlpha}}

	baseOffering := fixtureOfferings.Offerings[0]

	t.Run("unknown plan", func(t *testing.T) {
		offering := baseOffering
		offering.ID = "offering-bad-plan"
		offering.Plan = "missing-plan"
		offering.Model = "model-alpha"
		snapshot := &Snapshot{
			Plans:     plans,
			Models:    models,
			Offerings: &Offerings{Offerings: []Offering{offering}},
		}
		err := snapshot.Validate()
		if err == nil {
			t.Fatal("Validate accepted offering referencing unknown plan")
		}
		want := `offering "offering-bad-plan": unknown plan "missing-plan"; available plans: alpha, zeta`
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
	})

	t.Run("unknown model", func(t *testing.T) {
		offering := baseOffering
		offering.ID = "offering-bad-model"
		offering.Plan = "alpha"
		offering.Model = "missing-model"
		snapshot := &Snapshot{
			Plans:     plans,
			Models:    models,
			Offerings: &Offerings{Offerings: []Offering{offering}},
		}
		err := snapshot.Validate()
		if err == nil {
			t.Fatal("Validate accepted offering referencing unknown model")
		}
		want := `offering "offering-bad-model": unknown model "missing-model"; available models: model-alpha, model-zeta`
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
	})
}

func TestWorkloadValidateUnknownPeakTaskListsAvailableTasks(t *testing.T) {
	base := loadFixtureWorkload(t)
	t.Run("week", func(t *testing.T) {
		workload := *base
		zeta := base.Tasks[0]
		zeta.Name = "zeta"
		alpha := base.Tasks[1]
		alpha.Name = "alpha"
		// Deliberately declared out of lexical order (zeta before alpha).
		workload.Tasks = []Task{zeta, alpha}
		workload.Peaks = &Peaks{
			FiveHours: map[string]int{"alpha": 1},
			Week:      map[string]int{"missing": 1},
		}
		err := workload.Validate()
		if err == nil {
			t.Fatal("Validate accepted unknown peak task")
		}
		want := `peaks.week: unknown task "missing"; available tasks: alpha, zeta`
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
	})

	t.Run("five_hours", func(t *testing.T) {
		workload := *base
		zeta := base.Tasks[0]
		zeta.Name = "zeta"
		alpha := base.Tasks[1]
		alpha.Name = "alpha"
		workload.Tasks = []Task{zeta, alpha}
		workload.Peaks = &Peaks{
			FiveHours: map[string]int{"missing": 1},
			Week:      map[string]int{"alpha": 1},
		}
		err := workload.Validate()
		if err == nil {
			t.Fatal("Validate accepted unknown peak task")
		}
		want := `peaks.five_hours: unknown task "missing"; available tasks: alpha, zeta`
		if err.Error() != want {
			t.Errorf("error = %q, want %q", err.Error(), want)
		}
	})
}
