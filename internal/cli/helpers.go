package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
	"quotasim/internal/domain"
)

// ExitError carries a process exit code for cmd/quotasim. Code 1 is a
// configuration/data/flag error; code 2 means no feasible setup was found
// (the full output is still written to stdout).
type ExitError struct {
	Code int
	Err  error
}

func (e *ExitError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func mapPlanFlag(value string) (string, error) {
	switch value {
	case "go":
		return "opencode-go", nil
	case "go-plus":
		return "opencode-go-plus", nil
	case "payg":
		return "opencode-console", nil
	default:
		return "", fmt.Errorf("unknown plan %q: choose one of go|go-plus|payg", value)
	}
}

func loadCommandSnapshot(
	catalogDir string,
	loadEmbedded func() (*catalog.Snapshot, error),
	loadDir func(string) (*catalog.Snapshot, error),
) (*catalog.Snapshot, error) {
	if loadEmbedded == nil {
		loadEmbedded = catalog.LoadEmbeddedSnapshot
	}
	if loadDir == nil {
		loadDir = catalog.LoadSnapshotDir
	}
	if catalogDir != "" {
		snapshot, err := loadDir(catalogDir)
		if err != nil {
			return nil, fmt.Errorf("load catalog snapshot from %s: %w", catalogDir, err)
		}
		return snapshot, nil
	}
	snapshot, err := loadEmbedded()
	if err != nil {
		return nil, fmt.Errorf("load catalog snapshot: %w", err)
	}
	return snapshot, nil
}

func commandNow(now func() time.Time) time.Time {
	if now == nil {
		return time.Now()
	}
	return now()
}

func loadWorkloadFile(path string) (*catalog.Workload, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	doc, err := catalog.LoadWorkload(data)
	if err != nil {
		return nil, fmt.Errorf("workload file %q: %w", path, err)
	}
	return doc, nil
}

func loadCommandWorkload(
	configPath string,
	defaultPath func() (string, error),
	load func(path string) (*catalog.Workload, error),
) (*catalog.Workload, error) {
	workloadPath := configPath
	if workloadPath == "" {
		resolved, err := defaultPath()
		if err != nil {
			return nil, fmt.Errorf("resolve default workload path: %w", err)
		}
		workloadPath = resolved
	}
	workload, err := load(workloadPath)
	if err != nil {
		return nil, fmt.Errorf("load workload: %w", err)
	}
	return workload, nil
}

func loadCommandQuality(
	explicitPath string,
	defaultPath func() (string, error),
	load func(path string) (*catalog.Quality, error),
) (*catalog.Quality, []string, error) {
	if explicitPath != "" {
		loaded, err := load(explicitPath)
		if err != nil {
			return nil, nil, fmt.Errorf("load quality: %w", err)
		}
		var warnings []string
		if len(loaded.Evidence) == 0 {
			warnings = append(warnings, fmt.Sprintf(
				"quality file %q has empty evidence; all models are treated as unrated", explicitPath))
		}
		return loaded, warnings, nil
	}

	qualityPath, err := defaultPath()
	if err != nil {
		return nil, nil, fmt.Errorf("resolve default quality path: %w", err)
	}
	loaded, err := load(qualityPath)
	switch {
	case err == nil:
		var warnings []string
		if len(loaded.Evidence) == 0 {
			warnings = append(warnings, fmt.Sprintf(
				"quality file %q has empty evidence; all models are treated as unrated", qualityPath))
		}
		return loaded, warnings, nil
	case errors.Is(err, fs.ErrNotExist):
		quality := config.DefaultQuality()
		warnings := []string{fmt.Sprintf(
			"local quality file not found at %s; all models are treated as unrated (use --allow-unrated to include unrated offerings)",
			qualityPath)}
		return quality, warnings, nil
	default:
		return nil, nil, fmt.Errorf("load quality: %w", err)
	}
}

func renderAlignedRows(out io.Writer, rows [][]string) {
	if len(rows) == 0 {
		return
	}
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if width := utf8.RuneCountInString(cell); width > widths[i] {
				widths[i] = width
			}
		}
	}
	for _, row := range rows {
		var line strings.Builder
		for i, cell := range row {
			line.WriteString(cell)
			if i < len(row)-1 {
				padding := widths[i] - utf8.RuneCountInString(cell) + 2
				line.WriteString(strings.Repeat(" ", padding))
			}
		}
		fmt.Fprintln(out, strings.TrimRight(line.String(), " "))
	}
}

func mergeWarnings(warningLists ...[]string) []string {
	merged := make([]string, 0)
	return appendWarningsUnique(merged, warningLists...)
}

func appendWarningsUnique(existing []string, lists ...[]string) []string {
	seen := make(map[string]bool, len(existing))
	for _, warning := range existing {
		seen[warning] = true
	}
	for _, list := range lists {
		for _, warning := range list {
			if warning == "" || seen[warning] {
				continue
			}
			seen[warning] = true
			existing = append(existing, warning)
		}
	}
	return existing
}

func retainedPlanIDs(plans *catalog.Plans, offerings *catalog.Offerings, selectedPlanID string) map[string]bool {
	retained := make(map[string]bool)
	if selectedPlanID != "" {
		retained[selectedPlanID] = true
		return retained
	}
	if plans != nil {
		for _, plan := range plans.Plans {
			retained[plan.ID] = true
		}
	}
	if offerings != nil {
		for _, offering := range offerings.Offerings {
			retained[offering.Plan] = true
		}
	}
	return retained
}

func filterTrapWarnings(warnings []domain.TrapWarning, retainedPlans map[string]bool) []string {
	messages := make([]string, 0, len(warnings))
	for _, warning := range warnings {
		if !retainedPlans[warning.PlanID] {
			continue
		}
		if warning.OtherPlanID != "" && !retainedPlans[warning.OtherPlanID] {
			continue
		}
		messages = append(messages, warning.Message)
	}
	return messages
}

func v01NotAnsweredWarnings() []string {
	return []string{
		"Ollama is not answered in v0.1 (deferred to v0.2)",
		"annual terms are not answered in v0.1 (deferred to v0.2)",
		"payg overflow is not answered in v0.1 (deferred to v0.2)",
		"Go Teams is not answered in v0.1 (deferred to v0.2)",
		"multi-source quality is not answered in v0.1 (deferred to v0.2)",
		"catalog-sync is not answered in v0.1 (deferred to v0.2)",
	}
}
