package domain

import (
	"testing"

	"quotasim/internal/catalog"
)

func TestComputeUnknownQualityFloorListsAvailableBands(t *testing.T) {
	in := loadFixtureInput(t)
	workload := *in.Workload
	workload.Tasks = append([]catalog.Task(nil), in.Workload.Tasks...)
	workload.Tasks[1].QualityFloor = "ultra"
	in.Workload = &workload

	_, err := ComputeWithOptions(in, ComputeOptions{})
	if err == nil {
		t.Fatal("ComputeWithOptions accepted unknown quality_floor")
	}
	want := `task "hard": unknown quality_floor "ultra"; available bands: basic, frontier, standard, strong`
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
}
