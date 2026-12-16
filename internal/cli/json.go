package cli

import (
	"encoding/json"
	"io"
	"time"

	"quotasim/internal/catalog"
	"quotasim/internal/domain"
)

const jsonSchemaVersion = 1

type compareJSONView struct {
	SchemaVersion int                    `json:"schema_version"`
	GeneratedAt   string                 `json:"generated_at"`
	Workload      *catalog.Workload      `json:"workload"`
	Verdict       compareVerdictJSONView `json:"verdict"`
	Setups        []compareSetupJSONView `json:"setups"`
	Warnings      []string               `json:"warnings"`
}

type compareVerdictJSONView struct {
	RecommendedSubscription        *string  `json:"recommended_subscription"`
	RecommendedSubscriptionCostUSD *float64 `json:"recommended_subscription_cost_usd"`
	CheapestOverall                *string  `json:"cheapest_overall"`
	CheapestOverallCostUSD         *float64 `json:"cheapest_overall_cost_usd"`
	Reason                         string   `json:"reason"`
	Warnings                       []string `json:"warnings"`
}

type compareSetupJSONView struct {
	Plan          string                      `json:"plan"`
	ActualCostUSD float64                     `json:"actual_cost_usd"`
	Fit           string                      `json:"fit"`
	FitScope      string                      `json:"fit_scope"`
	MonthlyFit    *bool                       `json:"monthly_fit"`
	WindowFit     *bool                       `json:"window_fit"`
	Bottleneck    *compareBottleneckJSONView  `json:"bottleneck"`
	Assignment    []compareAssignmentJSONView `json:"assignment"`
}

type compareBottleneckJSONView struct {
	Window   string  `json:"window"`
	BurnPct  float64 `json:"burn_pct"`
	LimitPct float64 `json:"limit_pct"`
	Ratio    float64 `json:"ratio"`
}

type compareAssignmentJSONView struct {
	Task             string   `json:"task"`
	Model            string   `json:"model"`
	Offering         string   `json:"offering"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
}

type rankJSONView struct {
	SchemaVersion int                       `json:"schema_version"`
	GeneratedAt   string                    `json:"generated_at"`
	Workload      *catalog.Workload         `json:"workload"`
	Task          string                    `json:"task"`
	QualityFloor  string                    `json:"quality_floor"`
	Rows          []rankRowJSONView         `json:"rows"`
	Sensitivity   []rankSensitivityJSONView `json:"sensitivity"`
	Warnings      []string                  `json:"warnings"`
}

type rankRowJSONView struct {
	Model            string   `json:"model"`
	ModelName        string   `json:"model_name"`
	Plan             string   `json:"plan"`
	Offering         string   `json:"offering"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
	QualityBand      string   `json:"quality_band"`
	QualityScore     float64  `json:"quality_score"`
	QualityHarness   string   `json:"quality_harness"`
	Status           string   `json:"status"`
}

type rankSensitivityJSONView struct {
	Task     string                 `json:"task"`
	Plan     string                 `json:"plan"`
	Excluded []rankExcludedJSONView `json:"excluded"`
}

type rankExcludedJSONView struct {
	Task             string   `json:"task"`
	Plan             string   `json:"plan"`
	Offering         string   `json:"offering"`
	Model            string   `json:"model"`
	ModelName        string   `json:"model_name"`
	Reason           string   `json:"reason"`
	ListCostUSD      float64  `json:"list_cost_usd"`
	BurnPct          *float64 `json:"burn_pct"`
	EffectiveCostUSD float64  `json:"effective_cost_usd"`
	SelectedOffering string   `json:"selected_offering"`
	CostRatio        float64  `json:"cost_ratio"`
	CostBasis        string   `json:"cost_basis"`
}

func buildCompareJSONView(
	result *domain.Result,
	workload *catalog.Workload,
	now time.Time,
	warnings []string,
) compareJSONView {
	verdictWarnings := make([]string, 0, len(result.Verdict.Warnings))
	verdictWarnings = append(verdictWarnings, result.Verdict.Warnings...)
	if warnings == nil {
		warnings = []string{}
	} else {
		warnings = append([]string{}, warnings...)
	}

	reason := "no feasible setup"
	if result.Verdict.RecommendedSubscription != nil {
		reason = "cheapest fitting subscription"
	} else if result.Verdict.CheapestOverall != nil {
		reason = "no fitting subscription; cheapest overall fallback"
	}

	verdict := compareVerdictJSONView{
		RecommendedSubscription:        copyStringPtr(result.Verdict.RecommendedSubscription),
		RecommendedSubscriptionCostUSD: copyFloatPtr(result.Verdict.RecommendedSubscriptionCostUSD),
		CheapestOverall:                copyStringPtr(result.Verdict.CheapestOverall),
		CheapestOverallCostUSD:         copyFloatPtr(result.Verdict.CheapestOverallCostUSD),
		Reason:                         reason,
		Warnings:                       verdictWarnings,
	}

	setups := make([]compareSetupJSONView, 0, len(result.Setups))
	for _, setup := range result.Setups {
		setupView := compareSetupJSONView{
			Plan:          setup.PlanID,
			ActualCostUSD: setup.ActualCostUSD,
			Fit:           setup.Fit,
			FitScope:      setup.FitScope,
		}
		if setup.Metered {
			monthlyFit := setup.MonthlyFit
			setupView.MonthlyFit = &monthlyFit
			if setup.WindowFit != nil {
				windowFit := *setup.WindowFit
				setupView.WindowFit = &windowFit
			}
		}
		if setup.Bottleneck != nil {
			setupView.Bottleneck = &compareBottleneckJSONView{
				Window:   setup.Bottleneck.Window,
				BurnPct:  setup.Bottleneck.BurnPct,
				LimitPct: setup.Bottleneck.LimitPct,
				Ratio:    setup.Bottleneck.Ratio,
			}
		}
		setupView.Assignment = make([]compareAssignmentJSONView, 0, len(setup.Assignment))
		for _, assignment := range setup.Assignment {
			view := compareAssignmentJSONView{
				Task:             assignment.Task,
				Model:            assignment.ModelID,
				Offering:         assignment.OfferingID,
				ListCostUSD:      assignment.ListCostUSD,
				EffectiveCostUSD: assignment.EffectiveCostUSD,
			}
			if setup.Metered {
				burnPct := assignment.BurnPct
				view.BurnPct = &burnPct
			}
			setupView.Assignment = append(setupView.Assignment, view)
		}
		setups = append(setups, setupView)
	}

	return compareJSONView{
		SchemaVersion: jsonSchemaVersion,
		GeneratedAt:   now.UTC().Format(time.RFC3339),
		Workload:      workload,
		Verdict:       verdict,
		Setups:        setups,
		Warnings:      warnings,
	}
}

func buildRankJSONView(
	result *domain.Result,
	workload *catalog.Workload,
	task catalog.Task,
	rows []domain.RankRow,
	retainedPlans map[string]bool,
	paygPlans map[string]bool,
	now time.Time,
	warnings []string,
) rankJSONView {
	if warnings == nil {
		warnings = []string{}
	} else {
		warnings = append([]string{}, warnings...)
	}

	rowViews := make([]rankRowJSONView, 0, len(rows))
	for _, row := range rows {
		band := row.QualityBand
		if band == "" {
			band = "unrated"
		}
		status := row.Status
		if status == domain.StatusEligible {
			status = "eligible"
		}
		view := rankRowJSONView{
			Model:            row.ModelID,
			ModelName:        row.ModelName,
			Plan:             row.PlanID,
			Offering:         row.OfferingID,
			ListCostUSD:      row.ListCostUSD,
			EffectiveCostUSD: row.EffectiveCostUSD,
			QualityBand:      band,
			QualityScore:     row.QualityScore,
			QualityHarness:   row.QualityHarness,
			Status:           status,
		}
		if !paygPlans[row.PlanID] {
			burnPct := row.BurnPct
			view.BurnPct = &burnPct
		}
		rowViews = append(rowViews, view)
	}

	sensitivityViews := make([]rankSensitivityJSONView, 0)
	for _, sensitivity := range result.Sensitivity {
		if sensitivity.Task != task.Name {
			continue
		}
		if !retainedPlans[sensitivity.PlanID] {
			continue
		}
		excludedViews := make([]rankExcludedJSONView, 0, len(sensitivity.Excluded))
		for _, candidate := range sensitivity.Excluded {
			view := rankExcludedJSONView{
				Task:             candidate.Task,
				Plan:             candidate.PlanID,
				Offering:         candidate.OfferingID,
				Model:            candidate.ModelID,
				ModelName:        candidate.ModelName,
				Reason:           candidate.Reason,
				ListCostUSD:      candidate.ListCostUSD,
				EffectiveCostUSD: candidate.EffectiveCostUSD,
				SelectedOffering: candidate.SelectedOfferingID,
				CostRatio:        candidate.CostRatio,
				CostBasis:        candidate.CostBasis,
			}
			if candidate.CostBasis != domain.CostBasisListCost {
				burnPct := candidate.BurnPct
				view.BurnPct = &burnPct
			}
			excludedViews = append(excludedViews, view)
		}
		sensitivityViews = append(sensitivityViews, rankSensitivityJSONView{
			Task:     sensitivity.Task,
			Plan:     sensitivity.PlanID,
			Excluded: excludedViews,
		})
	}

	return rankJSONView{
		SchemaVersion: jsonSchemaVersion,
		GeneratedAt:   now.UTC().Format(time.RFC3339),
		Workload:      workload,
		Task:          task.Name,
		QualityFloor:  task.QualityFloor,
		Rows:          rowViews,
		Sensitivity:   sensitivityViews,
		Warnings:      warnings,
	}
}

func copyStringPtr(value *string) *string {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func copyFloatPtr(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copied := *value
	return &copied
}

func writeJSON(out io.Writer, value any) error {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writeCompareJSON(
	out io.Writer,
	result *domain.Result,
	workload *catalog.Workload,
	now time.Time,
	warnings []string,
) error {
	return writeJSON(out, buildCompareJSONView(result, workload, now, warnings))
}

func writeRankJSON(
	out io.Writer,
	result *domain.Result,
	workload *catalog.Workload,
	task catalog.Task,
	rows []domain.RankRow,
	retainedPlans map[string]bool,
	paygPlans map[string]bool,
	now time.Time,
	warnings []string,
) error {
	return writeJSON(out, buildRankJSONView(
		result, workload, task, rows, retainedPlans, paygPlans, now, warnings))
}
