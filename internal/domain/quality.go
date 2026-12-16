package domain

import (
	"fmt"
	"sort"
	"strings"
	"unicode"

	"quotasim/internal/catalog"
)

// Exclusion Reason values reported by ExcludedCandidate.Reason.
const (
	ReasonBelowFloor = "below_floor"
	ReasonUnrated    = "unrated"
	ReasonPromo      = "promo"
	ReasonTraining   = "training"
	ReasonUnmetered  = "unmetered"
)

// Rank status values reported by RankRow.Status. The empty string means the
// row is eligible for the task's quality floor and default filters.
const (
	StatusEligible    = ""
	StatusUnrated     = "unrated"
	StatusPromo       = "promo"
	StatusTrainOnData = "train_on_data"
	StatusUnmetered   = "unmetered"
	StatusBelowFloor  = "below_floor"
)

// CostBasis values reported by ExcludedCandidate.CostBasis.
const (
	CostBasisBurn     = "burn"
	CostBasisListCost = "list_cost"
)

// ExcludedCandidate is one offering excluded from a task's eligible set, with
// its cost comparison against the selected offering. CostRatio is
// selected/excluded on CostBasis (burn or list cost), or 0 when the excluded
// denominator is <= compareEpsilon or no selected offering exists. Render as
// "selected model costs X× as much" or "burn is X× higher"; never "X× cheaper".
type ExcludedCandidate struct {
	Task               string
	PlanID             string
	OfferingID         string
	ModelID            string
	ModelName          string
	Reason             string
	ListCostUSD        float64
	BurnFraction       float64
	BurnPct            float64
	EffectiveCostUSD   float64
	SelectedOfferingID string
	CostRatio          float64
	CostBasis          string
}

// Sensitivity holds the excluded candidates for one task x plan pair. Excluded
// is deterministically sorted by the comparison cost (burn for metered plans,
// list cost for PAYG), then model name and offering id.
type Sensitivity struct {
	Task     string
	PlanID   string
	Excluded []ExcludedCandidate
}

// RankRow is one task x plan x offering ranking row. Status is empty for an
// eligible row; non-empty values use the unrated|promo|train_on_data|
// unmetered|below_floor enum.
type RankRow struct {
	Task             string
	PlanID           string
	OfferingID       string
	ModelID          string
	ModelName        string
	ListCostUSD      float64
	BurnFraction     float64
	BurnPct          float64
	EffectiveCostUSD float64
	QualityBand      string
	QualityScore     float64
	QualityHarness   string
	Status           string
}

// offeringQuality is the selected-evidence evaluation for one offering.
type offeringQuality struct {
	evidence    *catalog.Evidence
	bandID      string
	bandIdx     int
	score       float64
	harness     string
	variant     string
	match       string
	source      string
	sourceURL   string
	measuredAt  string
	bandMatched bool
}

// selectEvidence consumes only selected:true records; alternates never
// participate in eligibility. If an in-memory quality document carries more
// than one selected record, the deterministic priority is variant exact match,
// then the OpenCode harness, then an independent reviewed record. Score size is
// never used to pick an evidence record.
func selectEvidence(records []catalog.Evidence, offering *catalog.Offering) *catalog.Evidence {
	var best *catalog.Evidence
	bestRank := -1
	for i := range records {
		if !records[i].Selected {
			continue
		}
		rank := evidencePriority(records[i], offering)
		if best == nil || rank > bestRank {
			best = &records[i]
			bestRank = rank
		}
	}
	return best
}

func evidencePriority(evidence catalog.Evidence, offering *catalog.Offering) int {
	rank := 0
	// Lexicographic bits: variant exact (4) > OpenCode harness (2) >
	// reviewed independent record (1). Score is deliberately absent.
	if variantMatchesOffering(evidence.Variant, offering) {
		rank += 4
	}
	if evidence.Harness == "opencode" {
		rank += 2
	}
	if evidence.Source == "independent" {
		rank += 1
	}
	return rank
}

func normalizeVariant(value string) string {
	fields := strings.FieldsFunc(strings.ToLower(value), func(r rune) bool {
		return unicode.IsSpace(r) || r == '-' || r == '_'
	})
	return strings.Join(fields, " ")
}

// variantMatchesOffering compares the normalized evidence variant against the
// offering variant (falling back to provider_model_id only when variant is
// empty). It normalizes case and space/hyphen/underscore separators, and does
// not perform fuzzy aliasing.
func variantMatchesOffering(evidenceVariant string, offering *catalog.Offering) bool {
	evidenceNorm := normalizeVariant(evidenceVariant)
	offeringNorm := normalizeVariant(offering.Variant)
	if offeringNorm == "" {
		offeringNorm = normalizeVariant(offering.ProviderModelID)
	}
	if evidenceNorm == "" && offeringNorm == "" {
		// Synthetic in-memory inputs may omit variant metadata on both sides.
		return true
	}
	return evidenceNorm != "" && evidenceNorm == offeringNorm
}

func evaluateOfferingQuality(
	offering *catalog.Offering,
	modelID string,
	quality *catalog.Quality,
	addWarning func(string),
) offeringQuality {
	info := offeringQuality{bandIdx: -1}
	selected := selectEvidence(quality.Evidence[modelID], offering)
	if selected == nil {
		return info
	}
	info.evidence = selected
	info.harness = selected.Harness
	info.variant = selected.Variant
	info.match = selected.Match
	info.source = selected.Source
	info.sourceURL = selected.SourceURL
	info.measuredAt = selected.MeasuredAt

	if selected.Harness != "" && selected.Harness != "opencode" {
		addWarning(fmt.Sprintf("score measured in %s; may differ from OpenCode", selected.Harness))
	}
	if selected.Match != "exact" {
		addWarning(fmt.Sprintf(
			"offering %q (model %q): quality evidence match %q is not exact; treating as unrated",
			offering.ID, modelID, selected.Match))
		return info
	}
	if !variantMatchesOffering(selected.Variant, offering) {
		addWarning(fmt.Sprintf(
			"offering %q (model %q): quality evidence variant %q does not match offering variant %q; treating as unrated",
			offering.ID, modelID, selected.Variant, offering.Variant))
		return info
	}
	for i, band := range quality.Bands {
		if selected.Score >= band.Min {
			info.bandID = band.ID
			info.bandIdx = i
			info.score = selected.Score
			info.bandMatched = true
			return info
		}
	}
	addWarning(fmt.Sprintf(
		"offering %q (model %q): quality score %v falls in no band; treating as unrated",
		offering.ID, modelID, selected.Score))
	return info
}

// forceUnratedQuality marks an offering admitted only via AllowUnrated. Its
// band is "unrated", its score is forced to 0, and its bandIdx sits below every
// scored band so it loses quality tie-breaks.
func forceUnratedQuality(quality offeringQuality, bandCount int) offeringQuality {
	quality.bandID = "unrated"
	quality.bandIdx = bandCount
	quality.score = 0
	quality.bandMatched = true
	return quality
}

// classifyOffering applies the fixed exclusion priority:
// promo > training > unmetered > unrated > below_floor.
func classifyOffering(offering *catalog.Offering, payg bool, quality offeringQuality, floorIdx int) (status, reason string) {
	if offering.Promo {
		return StatusPromo, ReasonPromo
	}
	if offering.TrainOnData {
		return StatusTrainOnData, ReasonTraining
	}
	if !payg && (offering.AllowanceUSD == nil || *offering.AllowanceUSD <= 0) {
		return StatusUnmetered, ReasonUnmetered
	}
	if !quality.bandMatched {
		return StatusUnrated, ReasonUnrated
	}
	if quality.bandIdx > floorIdx {
		return StatusBelowFloor, ReasonBelowFloor
	}
	return StatusEligible, ""
}

func rankRowFromEval(task, planID string, ev candidateEval) RankRow {
	return RankRow{
		Task:             task,
		PlanID:           planID,
		OfferingID:       ev.offering.ID,
		ModelID:          ev.model.ID,
		ModelName:        ev.model.Name,
		ListCostUSD:      ev.listCost,
		BurnFraction:     ev.burnFraction,
		BurnPct:          ev.burnPct,
		EffectiveCostUSD: ev.effectiveCost,
		QualityBand:      ev.quality.bandID,
		QualityScore:     ev.quality.score,
		QualityHarness:   ev.quality.harness,
		Status:           ev.status,
	}
}

func buildSensitivity(task string, plan *catalog.Plan, payg bool, evals []candidateEval, winner *candidateEval) Sensitivity {
	basis := CostBasisBurn
	if payg {
		basis = CostBasisListCost
	}
	selectedOfferingID := ""
	if winner != nil {
		selectedOfferingID = winner.offering.ID
	}
	excluded := make([]ExcludedCandidate, 0)
	for _, ev := range evals {
		if ev.status == StatusEligible {
			continue
		}
		ratio := 0.0
		if winner != nil {
			var selected, denom float64
			if basis == CostBasisBurn {
				selected = winner.burnFraction
				denom = ev.burnFraction
			} else {
				selected = winner.listCost
				denom = ev.listCost
			}
			if denom > compareEpsilon {
				ratio = selected / denom
			}
		}
		excluded = append(excluded, ExcludedCandidate{
			Task:               task,
			PlanID:             plan.ID,
			OfferingID:         ev.offering.ID,
			ModelID:            ev.model.ID,
			ModelName:          ev.model.Name,
			Reason:             ev.reason,
			ListCostUSD:        ev.listCost,
			BurnFraction:       ev.burnFraction,
			BurnPct:            ev.burnPct,
			EffectiveCostUSD:   ev.effectiveCost,
			SelectedOfferingID: selectedOfferingID,
			CostRatio:          ratio,
			CostBasis:          basis,
		})
	}
	sortExcluded(excluded, basis)
	return Sensitivity{Task: task, PlanID: plan.ID, Excluded: excluded}
}

func sortExcluded(candidates []ExcludedCandidate, basis string) {
	sort.SliceStable(candidates, func(i, j int) bool {
		a, b := candidates[i], candidates[j]
		var ca, cb float64
		if basis == CostBasisBurn {
			ca, cb = a.BurnFraction, b.BurnFraction
		} else {
			ca, cb = a.ListCostUSD, b.ListCostUSD
		}
		if !floatEqual(ca, cb) {
			return ca < cb
		}
		if a.ModelName != b.ModelName {
			return a.ModelName < b.ModelName
		}
		if a.OfferingID != b.OfferingID {
			return a.OfferingID < b.OfferingID
		}
		return a.Reason < b.Reason
	})
}

func sortRankRows(rows []RankRow) {
	sort.SliceStable(rows, func(i, j int) bool {
		return rankRowLess(rows[i], rows[j])
	})
}

// rankRowLess implements SPEC §6.2 ordering: effective cost, burn fraction,
// list cost, model name, plan id, offering id, with compareEpsilon for float
// equality.
func rankRowLess(a, b RankRow) bool {
	if !floatEqual(a.EffectiveCostUSD, b.EffectiveCostUSD) {
		return a.EffectiveCostUSD < b.EffectiveCostUSD
	}
	if !floatEqual(a.BurnFraction, b.BurnFraction) {
		return a.BurnFraction < b.BurnFraction
	}
	if !floatEqual(a.ListCostUSD, b.ListCostUSD) {
		return a.ListCostUSD < b.ListCostUSD
	}
	if a.ModelName != b.ModelName {
		return a.ModelName < b.ModelName
	}
	if a.PlanID != b.PlanID {
		return a.PlanID < b.PlanID
	}
	return a.OfferingID < b.OfferingID
}

// RankRows returns the eligible rows for task sorted by SPEC §6.2 order.
func (r *Result) RankRows(task string) []RankRow {
	if r == nil {
		return []RankRow{}
	}
	all := r.rankRowsByTask[task]
	rows := make([]RankRow, 0, len(all))
	for _, row := range all {
		if row.Status == StatusEligible {
			rows = append(rows, row)
		}
	}
	return rows
}

// RankRowsAll returns every row for task, including excluded statuses, sorted
// by SPEC §6.2 order.
func (r *Result) RankRowsAll(task string) []RankRow {
	if r == nil {
		return []RankRow{}
	}
	all := r.rankRowsByTask[task]
	rows := make([]RankRow, len(all))
	copy(rows, all)
	return rows
}
