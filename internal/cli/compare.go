package cli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"quotasim/internal/catalog"
	"quotasim/internal/config"
	"quotasim/internal/domain"
)

const compareLong = `Compare OpenCode Go, Go Plus, and Console PAYG against your workload.

Reads the local workload.yaml (or --config FILE) and local quality evidence
(default ~/.config/quotasim/quality.yaml or --quality FILE), then prints the
rule A dual verdict, a compact plan table, warnings, and optionally per-task
cost/time/quality details with --explain.

quotasim does not ship or distribute third-party quality data. If the default
quality file is missing, all models are treated as unrated and a warning is
printed; use --allow-unrated to include unrated offerings in assignments.

Not answered in v0.1: Ollama, annual terms, payg overflow, Go Teams,
multi-source quality, and catalog-sync.`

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

type compareOptions struct {
	plan          string
	explain       bool
	includeFree   bool
	allowTraining bool
	allowUnrated  bool
	quality       string
	config        string
}

type compareDeps struct {
	loadSnapshot        func() (*catalog.Snapshot, error)
	loadWorkload        func(path string) (*catalog.Workload, error)
	loadQuality         func(path string) (*catalog.Quality, error)
	defaultWorkloadPath func() (string, error)
	defaultQualityPath  func() (string, error)
}

func defaultCompareDeps() compareDeps {
	return compareDeps{
		loadSnapshot: catalog.LoadEmbeddedSnapshot,
		loadWorkload: func(path string) (*catalog.Workload, error) {
			data, err := os.ReadFile(path)
			if err != nil {
				return nil, err
			}
			doc, err := catalog.LoadWorkload(data)
			if err != nil {
				return nil, fmt.Errorf("workload file %q: %w", path, err)
			}
			return doc, nil
		},
		loadQuality:         catalog.LoadQualityFile,
		defaultWorkloadPath: config.DefaultWorkloadPath,
		defaultQualityPath:  config.DefaultQualityPath,
	}
}

func newCompareCmd(deps compareDeps) *cobra.Command {
	opts := compareOptions{}
	cmd := &cobra.Command{
		Use:           "compare",
		Short:         "Compare plans and models for your workload",
		Long:          compareLong,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				err := fmt.Errorf("compare takes no positional arguments, got %q", args[0])
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				return &ExitError{Code: 1, Err: err}
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if err := runCompare(cmd, opts, deps); err != nil {
				var exitErr *ExitError
				if errors.As(err, &exitErr) && exitErr.Code == 2 {
					return exitErr
				}
				fmt.Fprintln(cmd.ErrOrStderr(), "Error:", err)
				if errors.As(err, &exitErr) {
					return exitErr
				}
				return &ExitError{Code: 1, Err: err}
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&opts.plan, "plan", "", "restrict to one plan: go, go-plus, payg")
	cmd.Flags().BoolVar(&opts.explain, "explain", false, "expand per-task costs, time weighting, and selected quality evidence")
	cmd.Flags().BoolVar(&opts.includeFree, "include-free", false, "accepted for compatibility; does not change compare output")
	cmd.Flags().BoolVar(&opts.allowTraining, "allow-training", false, "accepted for compatibility; does not change compare output")
	cmd.Flags().BoolVar(&opts.allowUnrated, "allow-unrated", false, "allow unrated offerings into assignments and mark them unrated")
	cmd.Flags().StringVar(&opts.quality, "quality", "", "local quality evidence file (default: user config directory)")
	cmd.Flags().StringVar(&opts.config, "config", "", "workload YAML file (default: user config directory)")
	cmd.SetFlagErrorFunc(func(c *cobra.Command, err error) error {
		fmt.Fprintln(c.ErrOrStderr(), "Error:", err)
		return &ExitError{Code: 1, Err: err}
	})
	return cmd
}

func runCompare(cmd *cobra.Command, opts compareOptions, deps compareDeps) error {
	var planID string
	if opts.plan != "" {
		mapped, err := mapPlanFlag(opts.plan)
		if err != nil {
			return err
		}
		planID = mapped
	}

	snapshot, err := deps.loadSnapshot()
	if err != nil {
		return fmt.Errorf("load catalog snapshot: %w", err)
	}

	workloadPath := opts.config
	if workloadPath == "" {
		workloadPath, err = deps.defaultWorkloadPath()
		if err != nil {
			return fmt.Errorf("resolve default workload path: %w", err)
		}
	}
	workload, err := deps.loadWorkload(workloadPath)
	if err != nil {
		return fmt.Errorf("load workload: %w", err)
	}

	var quality *catalog.Quality
	var cliWarnings []string
	if opts.quality != "" {
		loaded, err := deps.loadQuality(opts.quality)
		if err != nil {
			return fmt.Errorf("load quality: %w", err)
		}
		quality = loaded
		if len(loaded.Evidence) == 0 {
			cliWarnings = append(cliWarnings, fmt.Sprintf(
				"quality file %q has empty evidence; all models are treated as unrated", opts.quality))
		}
	} else {
		qualityPath, err := deps.defaultQualityPath()
		if err != nil {
			return fmt.Errorf("resolve default quality path: %w", err)
		}
		loaded, err := deps.loadQuality(qualityPath)
		switch {
		case err == nil:
			quality = loaded
			if len(loaded.Evidence) == 0 {
				cliWarnings = append(cliWarnings, fmt.Sprintf(
					"quality file %q has empty evidence; all models are treated as unrated", qualityPath))
			}
		case errors.Is(err, fs.ErrNotExist):
			quality = config.DefaultQuality()
			cliWarnings = append(cliWarnings, fmt.Sprintf(
				"local quality file not found at %s; all models are treated as unrated (use --allow-unrated to include unrated offerings)",
				qualityPath))
		default:
			return fmt.Errorf("load quality: %w", err)
		}
	}

	computeOpts := domain.ComputeOptions{AllowUnrated: opts.allowUnrated}
	if planID != "" {
		computeOpts.PlanIDs = []string{planID}
	}
	result, err := domain.ComputeWithOptions(domain.Input{
		Plans:     snapshot.Plans,
		Models:    snapshot.Models,
		Offerings: snapshot.Offerings,
		Quality:   quality,
		Workload:  workload,
	}, computeOpts)
	if err != nil {
		return fmt.Errorf("compute comparison: %w", err)
	}

	warnings := mergeWarnings(result.Warnings, result.Verdict.Warnings)
	warnings = appendWarningsUnique(warnings, cliWarnings)
	if result.Verdict.RecommendedSubscription == nil && result.Verdict.CheapestOverall != nil {
		warnings = appendWarningsUnique(warnings, []string{fmt.Sprintf(
			"no fitting subscription; primary recommendation falls back to cheapest overall: %s",
			planDisplayName(*result.Verdict.CheapestOverall))})
	}
	warnings = appendWarningsUnique(warnings, v01NotAnsweredWarnings())

	out := cmd.OutOrStdout()
	renderVerdict(out, result)
	fmt.Fprintln(out)
	renderCompareTable(out, result, workload)
	if opts.explain {
		fmt.Fprintln(out)
		if err := renderExplain(out, result, workload, snapshot.Offerings); err != nil {
			return err
		}
	}
	if len(warnings) > 0 {
		fmt.Fprintln(out)
		for _, warning := range warnings {
			fmt.Fprintf(out, "Warning: %s\n", warning)
		}
	}

	if result.Verdict.RecommendedSubscription == nil && result.Verdict.CheapestOverall == nil {
		return &ExitError{Code: 2, Err: errors.New("no feasible setup")}
	}
	return nil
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

func planDisplayName(planID string) string {
	switch planID {
	case "opencode-go":
		return "OpenCode Go"
	case "opencode-go-plus":
		return "Go Plus"
	case "opencode-console":
		return "Console PAYG"
	default:
		return planID
	}
}

func renderVerdict(out io.Writer, result *domain.Result) {
	var b strings.Builder
	b.WriteString("Verdict: Cheapest point estimate: ")
	if result.Verdict.CheapestOverall != nil {
		b.WriteString(planDisplayName(*result.Verdict.CheapestOverall))
		b.WriteString(" ")
		b.WriteString(formatMoney(verdictCost(result, *result.Verdict.CheapestOverall, result.Verdict.CheapestOverallCostUSD)))
	} else {
		b.WriteString("none")
	}
	b.WriteString(". Cheapest fitting subscription: ")
	if result.Verdict.RecommendedSubscription != nil {
		id := *result.Verdict.RecommendedSubscription
		b.WriteString(planDisplayName(id))
		b.WriteString(" ")
		b.WriteString(formatMoney(verdictCost(result, id, result.Verdict.RecommendedSubscriptionCostUSD)))
		if setup, ok := findSetup(result, id); ok {
			b.WriteString(verdictSummary(setup))
		}
	} else {
		b.WriteString("none")
	}
	b.WriteString(".")
	fmt.Fprintln(out, b.String())
}

func verdictCost(result *domain.Result, planID string, cost *float64) float64 {
	if cost != nil {
		return *cost
	}
	if setup, ok := findSetup(result, planID); ok {
		return setup.ActualCostUSD
	}
	return 0
}

func findSetup(result *domain.Result, planID string) (domain.Setup, bool) {
	for _, setup := range result.Setups {
		if setup.PlanID == planID {
			return setup, true
		}
	}
	return domain.Setup{}, false
}

func verdictSummary(setup domain.Setup) string {
	monthly := formatPct(setup.MonthlyBurnPct)
	if setup.Fit == domain.FitUnknown || setup.FitScope == domain.FitScopeMonthlyOnly || setup.WindowFit == nil {
		return fmt.Sprintf(" (monthly %s; monthly is the tightest checked limit)", monthly)
	}
	fiveHour := 0.0
	for _, check := range setup.LimitChecks {
		if check.Span == "5h" {
			fiveHour = check.BurnPct
			break
		}
	}
	label := "monthly"
	if setup.Bottleneck != nil {
		label = bottleneckLabel(setup.Bottleneck.Window)
	}
	return fmt.Sprintf(" (monthly %s, 5h %s; %s is the tightest checked limit)",
		monthly, formatPct(fiveHour), label)
}

func bottleneckLabel(window string) string {
	switch window {
	case "30d":
		return "monthly"
	case "7d":
		return "weekly"
	case "5h":
		return "5h"
	default:
		return window
	}
}

func renderCompareTable(out io.Writer, result *domain.Result, workload *catalog.Workload) {
	setups := sortedSetups(result.Setups)
	rows := make([][]string, 0, len(setups)+1)
	rows = append(rows, []string{"PLAN", "ACTUAL $/MO", "FIT", "BOTTLENECK", "ASSIGNMENT"})
	for _, setup := range setups {
		rows = append(rows, []string{
			planDisplayName(setup.PlanID),
			formatAmount(setup.ActualCostUSD),
			formatFit(setup),
			formatBottleneck(setup),
			formatAssignment(setup, workload),
		})
	}
	renderAlignedRows(out, rows)
}

func sortedSetups(setups []domain.Setup) []domain.Setup {
	sorted := make([]domain.Setup, len(setups))
	copy(sorted, setups)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i], sorted[j]
		if fitRank(a.Fit) != fitRank(b.Fit) {
			return fitRank(a.Fit) < fitRank(b.Fit)
		}
		if !floatEqual(a.ActualCostUSD, b.ActualCostUSD) {
			return a.ActualCostUSD < b.ActualCostUSD
		}
		if a.Metered && b.Metered && !floatEqual(a.MonthlyBurnPct, b.MonthlyBurnPct) {
			return a.MonthlyBurnPct < b.MonthlyBurnPct
		}
		return a.PlanID < b.PlanID
	})
	return sorted
}

func fitRank(fit string) int {
	switch fit {
	case domain.FitYes:
		return 0
	case domain.FitUnknown:
		return 1
	case domain.FitNo:
		return 2
	default:
		return 3
	}
}

func floatEqual(a, b float64) bool {
	scale := math.Max(1, math.Max(math.Abs(a), math.Abs(b)))
	return math.Abs(a-b) <= 1e-12*scale
}

func formatFit(setup domain.Setup) string {
	switch setup.Fit {
	case domain.FitYes:
		return "yes"
	case domain.FitUnknown:
		if setup.FitScope == domain.FitScopeMonthlyOnly {
			return "unknown (monthly only)"
		}
		return "unknown"
	case domain.FitNo:
		switch setup.FitScope {
		case domain.FitScopeNoEligible:
			return "no (no eligible model)"
		case domain.FitScopeBlocked:
			return "no (blocked)"
		default:
			return "no"
		}
	default:
		return setup.Fit
	}
}

func formatBottleneck(setup domain.Setup) string {
	if !setup.Metered || setup.NoEligible || setup.Bottleneck == nil {
		return "—"
	}
	if setup.Fit == domain.FitUnknown || setup.FitScope == domain.FitScopeMonthlyOnly || setup.WindowFit == nil {
		return "monthly only"
	}
	return fmt.Sprintf("%s %s", bottleneckLabel(setup.Bottleneck.Window), formatPct(setup.Bottleneck.BurnPct))
}

func formatAssignment(setup domain.Setup, workload *catalog.Workload) string {
	byTask := make(map[string]string, len(setup.Assignment))
	for _, assignment := range setup.Assignment {
		byTask[assignment.Task] = assignment.ModelName
	}
	parts := make([]string, 0, len(workload.Tasks))
	for _, task := range workload.Tasks {
		model, ok := byTask[task.Name]
		if !ok {
			parts = append(parts, task.Name+"=no eligible model")
			continue
		}
		parts = append(parts, task.Name+"="+model)
	}
	return strings.Join(parts, ", ")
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

func formatAmount(value float64) string {
	if value == 0 {
		value = 0
	}
	text := strconv.FormatFloat(value, 'f', 2, 64)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" || text == "-0" {
		return "0"
	}
	return text
}

func formatMoney(value float64) string {
	return "$" + formatAmount(value)
}

func formatPct(value float64) string {
	return strconv.FormatFloat(value, 'f', 1, 64) + "%"
}

func formatFloat(value float64) string {
	if value == 0 {
		value = 0
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

func renderExplain(out io.Writer, result *domain.Result, workload *catalog.Workload, offerings *catalog.Offerings) error {
	offeringsByID := make(map[string]catalog.Offering, len(offerings.Offerings))
	for _, offering := range offerings.Offerings {
		offeringsByID[offering.ID] = offering
	}
	referenceWeek := domain.ReferenceWeekMonday().Format("2006-01-02")
	fmt.Fprintln(out, "Explain:")
	for _, setup := range result.Setups {
		fmt.Fprintf(out, "Plan: %s (%s)\n", planDisplayName(setup.PlanID), setup.PlanID)
		assignmentsByTask := make(map[string]domain.TaskAssignment, len(setup.Assignment))
		for _, assignment := range setup.Assignment {
			assignmentsByTask[assignment.Task] = assignment
		}
		for _, task := range workload.Tasks {
			assignment, ok := assignmentsByTask[task.Name]
			if !ok {
				fmt.Fprintf(out, "  Task: %s (no eligible model)\n", task.Name)
				continue
			}
			fmt.Fprintf(out, "  Task: %s (%s, %s)\n", task.Name, assignment.ModelName, assignment.OfferingID)
			fmt.Fprintf(out, "    list_cost_usd: %s\n", formatFloat(assignment.ListCostUSD))
			if setup.Metered {
				fmt.Fprintf(out, "    burn_pct: %s%%\n", formatFloat(assignment.BurnPct))
			} else {
				fmt.Fprintln(out, "    burn_pct: —")
			}
			fmt.Fprintf(out, "    effective_cost_usd: %s\n", formatFloat(assignment.EffectiveCostUSD))
			fmt.Fprintf(out, "    per_month: %d\n", assignment.PerMonth)
			fmt.Fprintf(out, "    timezone: %s\n", workload.TimeProfile.Timezone)
			fmt.Fprintf(out, "    reference_week=%s\n", referenceWeek)
			fmt.Fprintf(out, "    active_hours: %s\n", formatActiveHours(workload.TimeProfile.ActiveHours))

			offering, ok := offeringsByID[assignment.OfferingID]
			if !ok {
				return fmt.Errorf("explain: offering %q not found", assignment.OfferingID)
			}
			weighting, err := domain.ComputeTimeWeighting(
				offering, workload.TimeProfile, domain.ReferenceWeekMonday())
			if err != nil {
				return fmt.Errorf("explain %s: %w", assignment.OfferingID, err)
			}
			fmt.Fprintf(out, "    multiplier: %s\n", formatFloat(weighting.Multiplier))
			fmt.Fprintf(out, "    share_base: %s\n", formatFloat(weighting.BaseShare))
			shares := make([]string, len(weighting.WindowShares))
			for i, share := range weighting.WindowShares {
				shares[i] = formatFloat(share)
			}
			fmt.Fprintf(out, "    share_w: [%s]\n", strings.Join(shares, ", "))

			fmt.Fprintln(out, "    quality:")
			fmt.Fprintf(out, "      band: %s\n", fieldOrDash(assignment.QualityBand))
			score := "—"
			if assignment.QualityBand != "" && assignment.QualityBand != "unrated" {
				score = formatFloat(assignment.QualityScore)
			}
			fmt.Fprintf(out, "      score: %s\n", score)
			fmt.Fprintf(out, "      harness: %s\n", fieldOrDash(assignment.QualityHarness))
			fmt.Fprintf(out, "      variant: %s\n", fieldOrDash(assignment.QualityVariant))
			fmt.Fprintf(out, "      match: %s\n", fieldOrDash(assignment.QualityMatch))
			fmt.Fprintf(out, "      source: %s\n", fieldOrDash(assignment.QualitySource))
			fmt.Fprintf(out, "      source_url: %s\n", fieldOrDash(assignment.QualitySourceURL))
			fmt.Fprintf(out, "      measured_at: %s\n", fieldOrDash(assignment.QualityMeasuredAt))
		}
	}
	return nil
}

func formatActiveHours(activeHours []catalog.ActiveHours) string {
	parts := make([]string, 0, len(activeHours))
	for _, active := range activeHours {
		parts = append(parts, fmt.Sprintf("%s %s-%s",
			strings.Join(active.Days, ","), active.Start, active.End))
	}
	return strings.Join(parts, "; ")
}

func fieldOrDash(value string) string {
	if value == "" {
		return "—"
	}
	return value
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
