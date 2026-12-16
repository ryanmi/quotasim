package cli

import (
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
	"quotasim/internal/domain"
)

const rankLong = `Rank models for a task type by effective cost per task.

Reads the local workload.yaml (or --config FILE) and local quality evidence
(default ~/.config/quotasim/quality.yaml or --quality FILE), then prints the
eligible offerings for --task sorted by effective cost per task, followed by
excluded candidate sensitivity lines and warnings.

By default only eligible rows are shown. --all shows every offering with a
STATUS column (unrated, promo, train_on_data, unmetered, or below_floor);
--include-free and --allow-training add only the corresponding excluded rows to
the table without changing the ranking. --allow-unrated lets unrated offerings
enter the eligible ranking and marks them unrated.

quotasim does not ship or distribute third-party quality data. If the default
quality file is missing, all models are treated as unrated and a warning is
printed; use --allow-unrated to include unrated offerings.

Not answered in v0.1: Ollama, annual terms, payg overflow, Go Teams,
multi-source quality, and catalog-sync.`

type rankOptions struct {
	task          string
	plan          string
	jsonOutput    bool
	all           bool
	includeFree   bool
	allowTraining bool
	allowUnrated  bool
	catalog       string
	quality       string
	config        string
}

type rankDeps struct {
	loadSnapshot        func() (*catalog.Snapshot, error)
	loadCatalogDir      func(dir string) (*catalog.Snapshot, error)
	loadWorkload        func(path string) (*catalog.Workload, error)
	loadQuality         func(path string) (*catalog.Quality, error)
	defaultWorkloadPath func() (string, error)
	defaultQualityPath  func() (string, error)
	now                 func() time.Time
}

func defaultRankDeps() rankDeps {
	return rankDeps{
		loadSnapshot:        catalog.LoadEmbeddedSnapshot,
		loadCatalogDir:      catalog.LoadSnapshotDir,
		loadWorkload:        loadWorkloadFile,
		loadQuality:         catalog.LoadQualityFile,
		defaultWorkloadPath: config.DefaultWorkloadPath,
		defaultQualityPath:  config.DefaultQualityPath,
		now:                 time.Now,
	}
}

func newRankCmd(deps rankDeps) *cobra.Command {
	opts := rankOptions{}
	cmd := &cobra.Command{
		Use:           "rank",
		Short:         "Rank eligible models for a task type",
		Long:          rankLong,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				err := fmt.Errorf("rank takes no positional arguments, got %q", args[0])
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				return &ExitError{Code: 1, Err: err}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runRank(cmd, opts, deps); err != nil {
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				var exitErr *ExitError
				if errors.As(err, &exitErr) {
					return exitErr
				}
				return &ExitError{Code: 1, Err: err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.task, "task", "", "task type from the workload (required)")
	cmd.Flags().StringVar(&opts.plan, "plan", "", "restrict to one plan: go, go-plus, payg")
	cmd.Flags().BoolVar(&opts.jsonOutput, "json", false, "output stable JSON instead of human-readable text")
	cmd.Flags().BoolVar(&opts.all, "all", false, "show all offerings with a STATUS column")
	cmd.Flags().BoolVar(&opts.includeFree, "include-free", false, "also show promo and unmetered offerings in the table")
	cmd.Flags().BoolVar(&opts.allowTraining, "allow-training", false, "also show train_on_data offerings in the table")
	cmd.Flags().BoolVar(&opts.allowUnrated, "allow-unrated", false, "allow unrated offerings into the ranking and mark them unrated")
	cmd.Flags().StringVar(&opts.catalog, "catalog", "", "catalog snapshot directory overriding the embedded snapshot")
	cmd.Flags().StringVar(&opts.quality, "quality", "", "local quality evidence file (default: user config directory)")
	cmd.Flags().StringVar(&opts.config, "config", "", "workload YAML file (default: user config directory)")
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		fmt.Fprintln(c.ErrOrStderr(), "Error:", err)
		return &ExitError{Code: 1, Err: err}
	})
	return cmd
}

func runRank(cmd *cobra.Command, opts rankOptions, deps rankDeps) error {
	var planID string
	if opts.plan != "" {
		mapped, err := mapPlanFlag(opts.plan)
		if err != nil {
			return err
		}
		planID = mapped
	}

	snapshot, err := loadCommandSnapshot(opts.catalog, deps.loadSnapshot, deps.loadCatalogDir)
	if err != nil {
		return err
	}

	retained := retainedPlanIDs(snapshot.Plans, snapshot.Offerings, planID)
	now := commandNow(deps.now)
	freshness, err := domain.EvaluateCatalogFreshness(snapshot.Plans, snapshot.Offerings, now, retained)
	if err != nil {
		return fmt.Errorf("evaluate catalog freshness: %w", err)
	}

	workload, err := loadCommandWorkload(opts.config, deps.defaultWorkloadPath, deps.loadWorkload)
	if err != nil {
		return err
	}
	task, err := resolveRankTask(opts.task, workload)
	if err != nil {
		return err
	}

	quality, cliWarnings, err := loadCommandQuality(opts.quality, deps.defaultQualityPath, deps.loadQuality)
	if err != nil {
		return err
	}

	computeOpts := domain.ComputeOptions{AllowUnrated: opts.allowUnrated}
	if planID != "" {
		computeOpts.PlanIDs = []string{planID}
	}
	input := domain.Input{
		Plans:     snapshot.Plans,
		Models:    snapshot.Models,
		Offerings: freshness.Offerings,
		Quality:   quality,
		Workload:  workload,
	}
	result, err := domain.ComputeWithOptions(input, computeOpts)
	if err != nil {
		return fmt.Errorf("compute ranking: %w", err)
	}

	trapWarnings := filterTrapWarnings(domain.DetectTraps(input), retained)
	warnings := mergeWarnings(result.Warnings, result.Verdict.Warnings)
	warnings = appendWarningsUnique(warnings, trapWarnings)
	warnings = appendWarningsUnique(warnings, freshness.Warnings)
	warnings = appendWarningsUnique(warnings, cliWarnings)
	warnings = appendWarningsUnique(warnings, v01NotAnsweredWarnings())

	out := cmd.OutOrStdout()
	if opts.jsonOutput {
		rows := selectRankRows(result, task.Name, opts)
		if err := writeRankJSON(
			out, result, workload, task, rows, retained,
			paygPlanSet(snapshot.Plans), now, warnings,
		); err != nil {
			return fmt.Errorf("write JSON output: %w", err)
		}
		return nil
	}

	fmt.Fprintf(out, "TASK %s — quality floor: %s (AA Coding Agent Index 2.1)\n",
		task.Name, task.QualityFloor)
	fmt.Fprintln(out)
	renderRankTable(out, result, task.Name, opts, paygPlanSet(snapshot.Plans))
	if lines := rankSensitivityLines(result, task); len(lines) > 0 {
		fmt.Fprintln(out)
		for _, line := range lines {
			fmt.Fprintln(out, line)
		}
	}
	if len(warnings) > 0 {
		fmt.Fprintln(out)
		for _, warning := range warnings {
			fmt.Fprintf(out, "Warning: %s\n", warning)
		}
	}
	return nil
}

func resolveRankTask(name string, workload *catalog.Workload) (catalog.Task, error) {
	names := make([]string, 0, len(workload.Tasks))
	for _, task := range workload.Tasks {
		names = append(names, task.Name)
		if task.Name == name {
			return task, nil
		}
	}
	available := strings.Join(names, "|")
	if available == "" {
		available = "(none)"
	}
	if name == "" {
		return catalog.Task{}, fmt.Errorf("--task is required: choose one of %s", available)
	}
	return catalog.Task{}, fmt.Errorf("unknown task %q: choose one of %s", name, available)
}

func paygPlanSet(plans *catalog.Plans) map[string]bool {
	payg := make(map[string]bool)
	if plans == nil {
		return payg
	}
	for _, plan := range plans.Plans {
		if plan.Meter == nil {
			payg[plan.ID] = true
		}
	}
	return payg
}

func selectRankRows(result *domain.Result, taskName string, opts rankOptions) []domain.RankRow {
	if opts.all {
		return result.RankRowsAll(taskName)
	}
	if !opts.includeFree && !opts.allowTraining {
		return result.RankRows(taskName)
	}
	all := result.RankRowsAll(taskName)
	rows := make([]domain.RankRow, 0, len(all))
	for _, row := range all {
		switch row.Status {
		case domain.StatusEligible:
			rows = append(rows, row)
		case domain.StatusPromo, domain.StatusUnmetered:
			if opts.includeFree {
				rows = append(rows, row)
			}
		case domain.StatusTrainOnData:
			if opts.allowTraining {
				rows = append(rows, row)
			}
		}
	}
	return rows
}

func renderRankTable(
	out io.Writer,
	result *domain.Result,
	taskName string,
	opts rankOptions,
	paygPlans map[string]bool,
) {
	rankRows := selectRankRows(result, taskName, opts)
	showStatus := false
	for _, row := range rankRows {
		if row.Status != domain.StatusEligible {
			showStatus = true
			break
		}
	}

	header := []string{"MODEL", "PLAN", "LIST $/TASK", "BURN/TASK", "EFFECTIVE $/TASK", "QUALITY (harness)"}
	if showStatus {
		header = append(header, "STATUS")
	}
	rows := make([][]string, 0, len(rankRows)+1)
	rows = append(rows, header)
	for _, row := range rankRows {
		burn := "—"
		if !paygPlans[row.PlanID] {
			burn = formatRankPct(row.BurnPct)
		}
		cells := []string{
			row.ModelName,
			rankPlanDisplayName(row.PlanID),
			formatRankCost(row.ListCostUSD),
			burn,
			formatRankCost(row.EffectiveCostUSD),
			formatRankQuality(row.QualityBand, row.QualityHarness),
		}
		if showStatus {
			status := row.Status
			if status == domain.StatusEligible {
				status = "—"
			}
			cells = append(cells, status)
		}
		rows = append(rows, cells)
	}
	renderAlignedRows(out, rows)
}

func rankPlanDisplayName(planID string) string {
	switch planID {
	case "opencode-go":
		return "Go"
	case "opencode-go-plus":
		return "Go Plus"
	case "opencode-console":
		return "Console PAYG"
	default:
		return planID
	}
}

func formatRankCost(value float64) string {
	if value == 0 {
		value = 0
	}
	text := strconv.FormatFloat(value, 'f', 4, 64)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" || text == "-0" {
		return "0"
	}
	return text
}

func formatRankPct(value float64) string {
	if value == 0 {
		value = 0
	}
	return strconv.FormatFloat(value, 'f', 3, 64) + "%"
}

func formatRankRatio(value float64) string {
	if value == 0 {
		value = 0
	}
	return strconv.FormatFloat(value, 'f', 1, 64) + "×"
}

func formatRankQuality(band, harness string) string {
	if band == "" {
		band = "unrated"
	}
	if harness == "" {
		harness = "—"
	}
	return fmt.Sprintf("%s (%s)", band, harness)
}

type rankBandKey struct {
	task       string
	planID     string
	offeringID string
}

func rankSensitivityLines(result *domain.Result, task catalog.Task) []string {
	bands := make(map[rankBandKey]string)
	for _, row := range result.RankRowsAll(task.Name) {
		bands[rankBandKey{task: row.Task, planID: row.PlanID, offeringID: row.OfferingID}] = row.QualityBand
	}

	lines := make([]string, 0)
	for _, sensitivity := range result.Sensitivity {
		if sensitivity.Task != task.Name || len(sensitivity.Excluded) == 0 {
			continue
		}
		for _, candidate := range sensitivity.Excluded {
			lines = append(lines, formatExcludedLine(candidate, task, bands))
		}
	}
	return lines
}

func formatExcludedLine(
	candidate domain.ExcludedCandidate,
	task catalog.Task,
	bands map[rankBandKey]string,
) string {
	label := "Excluded"
	tag := candidate.Reason
	switch candidate.Reason {
	case domain.ReasonUnrated:
		label = "Next excluded"
		tag = "unrated"
	case domain.ReasonBelowFloor:
		label = "Below floor"
		tag = bands[rankBandKey{
			task:       candidate.Task,
			planID:     candidate.PlanID,
			offeringID: candidate.OfferingID,
		}]
		if tag == "" {
			tag = "unrated"
		}
	case domain.ReasonPromo:
		label = "Promo"
		tag = "promo"
	case domain.ReasonTraining:
		label = "Training"
		tag = "training"
	case domain.ReasonUnmetered:
		label = "Unmetered"
		tag = "unmetered"
	}

	burn := "—"
	if candidate.CostBasis != domain.CostBasisListCost {
		burn = formatRankPct(candidate.BurnPct)
	}
	line := fmt.Sprintf("[%s] %s: %s (%s) — %s list, %s burn",
		rankPlanDisplayName(candidate.PlanID),
		label,
		candidate.ModelName,
		tag,
		formatRankCost(candidate.ListCostUSD),
		burn)

	if candidate.Reason == domain.ReasonBelowFloor {
		requires := fmt.Sprintf("%s requires %s", task.Name, task.QualityFloor)
		if candidate.CostRatio > 0 {
			return fmt.Sprintf("%s; selected model costs %s as much; %s.",
				line, formatRankRatio(candidate.CostRatio), requires)
		}
		return fmt.Sprintf("%s; %s.", line, requires)
	}
	if candidate.CostRatio > 0 {
		return fmt.Sprintf("%s; selected model costs %s as much.",
			line, formatRankRatio(candidate.CostRatio))
	}
	return line + "."
}
