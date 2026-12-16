package domain

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"quotasim/internal/catalog"
)

// TrapWarning Rule values.
const (
	TrapRuleSamePriceLowerAllowance = "same_price_lower_allowance"
	TrapRuleStickerVsBurn           = "sticker_vs_burn"
	TrapRuleDominatedOffering       = "dominated_offering"
	TrapRuleGoPlusUnitValue         = "go_plus_unit_value"
	TrapRuleOfferingFlag            = "offering_flag"
)

// TrapWarning is one catalog-level trap detection warning. The primary
// offering is described by PlanID/OfferingID/ModelID/ModelName and the
// counterpart offering by the Other* fields. Message is the canonical human
// text without the CLI "Warning: " prefix.
type TrapWarning struct {
	Rule                  string
	PlanID                string
	OtherPlanID           string
	OfferingID            string
	OtherOfferingID       string
	ModelID               string
	ModelName             string
	OtherModelID          string
	OtherModelName        string
	Task                  string
	Reason                string
	Ratio                 float64
	ListCostUSD           float64
	OtherListCostUSD      float64
	BurnPct               float64
	OtherBurnPct          float64
	AllowanceUSD          float64
	OtherAllowanceUSD     float64
	UnitAllowanceUSD      float64
	OtherUnitAllowanceUSD float64
	Message               string
}

type trapOfferingInfo struct {
	offering      *catalog.Offering
	plan          *catalog.Plan
	modelName     string
	allowance     float64
	hasAllowance  bool
	metered       bool
	listCosts     []float64
	costOK        []bool
	burnFractions []float64
	quality       offeringQuality
	bandMatched   bool
	bandIdx       int
}

// DetectTraps scans every offering in the catalog for the five trap rules.
// It does not modify the input and does not depend on CLI flags; callers
// filter returned warnings for display as needed. Results are sorted in the
// fixed rule -> PlanID -> Task -> OfferingID -> OtherOfferingID ->
// OtherPlanID -> Reason order.
func DetectTraps(in Input) []TrapWarning {
	warnings := make([]TrapWarning, 0)
	if in.Plans == nil || in.Models == nil || in.Offerings == nil || in.Workload == nil {
		return warnings
	}

	plansByID := make(map[string]*catalog.Plan, len(in.Plans.Plans))
	for i := range in.Plans.Plans {
		plansByID[in.Plans.Plans[i].ID] = &in.Plans.Plans[i]
	}
	modelsByID := make(map[string]*catalog.Model, len(in.Models.Models))
	for i := range in.Models.Models {
		modelsByID[in.Models.Models[i].ID] = &in.Models.Models[i]
	}
	quality := in.Quality
	if quality == nil {
		quality = &catalog.Quality{}
	}
	noopWarning := func(string) {}

	tasks := in.Workload.Tasks
	referenceMonday := ReferenceWeekMonday()
	infos := make([]trapOfferingInfo, len(in.Offerings.Offerings))
	for i := range in.Offerings.Offerings {
		offering := &in.Offerings.Offerings[i]
		info := trapOfferingInfo{
			offering:      offering,
			plan:          plansByID[offering.Plan],
			modelName:     offering.Model,
			listCosts:     make([]float64, len(tasks)),
			costOK:        make([]bool, len(tasks)),
			burnFractions: make([]float64, len(tasks)),
			quality:       evaluateOfferingQuality(offering, offering.Model, quality, noopWarning),
		}
		if model, ok := modelsByID[offering.Model]; ok && model.Name != "" {
			info.modelName = model.Name
		}
		if offering.AllowanceUSD != nil {
			info.allowance = *offering.AllowanceUSD
			info.hasAllowance = info.allowance > 0
		}
		info.metered = info.plan != nil && info.plan.Meter != nil
		info.bandMatched = info.quality.bandMatched
		info.bandIdx = info.quality.bandIdx
		for ti, task := range tasks {
			cost, _, err := ListCost(*offering, task, in.Workload.TimeProfile, referenceMonday)
			if err != nil {
				continue
			}
			info.listCosts[ti] = cost
			info.costOK[ti] = true
			if info.metered && info.hasAllowance {
				info.burnFractions[ti] = cost / info.allowance
			}
		}
		infos[i] = info
	}

	// 1. same price, lower allowance
	for i := 0; i < len(infos); i++ {
		a := &infos[i]
		for j := i + 1; j < len(infos); j++ {
			b := &infos[j]
			if a.offering.Plan != b.offering.Plan {
				continue
			}
			if a.offering.ID == b.offering.ID {
				continue
			}
			if !a.metered || !b.metered || !a.hasAllowance || !b.hasAllowance {
				continue
			}
			if !sameTrapPriceSchedule(a.offering.PriceSchedule, b.offering.PriceSchedule) {
				continue
			}
			if floatEqual(a.allowance, b.allowance) {
				continue
			}
			low, high := a, b
			if low.allowance > high.allowance {
				low, high = high, low
			}
			if low.allowance/high.allowance > 0.5+compareEpsilon {
				continue
			}
			ratio := high.allowance / low.allowance
			for ti, task := range tasks {
				if !low.costOK[ti] || !high.costOK[ti] {
					continue
				}
				lowBurn := low.burnFractions[ti]
				highBurn := high.burnFractions[ti]
				lowBurnPct := 100 * lowBurn
				highBurnPct := 100 * highBurn
				message := fmt.Sprintf(
					"same price, lower allowance: %s (%s, %s) burn %s vs %s %s; allowance %s vs %s (%s×)",
					low.modelName, a.offering.Plan, task.Name,
					formatTrapBurnPct(lowBurnPct), high.modelName, formatTrapBurnPct(highBurnPct),
					formatTrapUSD(low.allowance), formatTrapUSD(high.allowance),
					formatTrapRatio(ratio))
				warnings = append(warnings, TrapWarning{
					Rule:              TrapRuleSamePriceLowerAllowance,
					PlanID:            a.offering.Plan,
					OfferingID:        low.offering.ID,
					OtherOfferingID:   high.offering.ID,
					ModelID:           low.offering.Model,
					ModelName:         low.modelName,
					OtherModelID:      high.offering.Model,
					OtherModelName:    high.modelName,
					Task:              task.Name,
					Ratio:             ratio,
					BurnPct:           lowBurnPct,
					OtherBurnPct:      highBurnPct,
					AllowanceUSD:      low.allowance,
					OtherAllowanceUSD: high.allowance,
					Message:           message,
				})
			}
		}
	}

	// 2. sticker vs burn
	for i := 0; i < len(infos); i++ {
		a := &infos[i]
		for j := i + 1; j < len(infos); j++ {
			b := &infos[j]
			if a.offering.Plan != b.offering.Plan || a.offering.ID == b.offering.ID {
				continue
			}
			if !a.metered || !b.metered || !a.hasAllowance || !b.hasAllowance {
				continue
			}
			for ti, task := range tasks {
				if !a.costOK[ti] || !b.costOK[ti] {
					continue
				}
				aList, bList := a.listCosts[ti], b.listCosts[ti]
				aBurn, bBurn := a.burnFractions[ti], b.burnFractions[ti]
				var main, other *trapOfferingInfo
				switch {
				case trapStrictLess(aList, bList) && trapStrictGreater(aBurn, bBurn):
					main, other = a, b
				case trapStrictLess(bList, aList) && trapStrictGreater(bBurn, aBurn):
					main, other = b, a
				default:
					continue
				}
				mainList := main.listCosts[ti]
				otherList := other.listCosts[ti]
				mainBurn := main.burnFractions[ti]
				otherBurn := other.burnFractions[ti]
				mainBurnPct := 100 * mainBurn
				otherBurnPct := 100 * otherBurn
				ratio := mainBurn / otherBurn
				message := fmt.Sprintf(
					"sticker vs burn: %s (%s, %s) has lower list %s than %s %s but higher burn/effective unit cost: %s vs %s, %s× higher",
					main.modelName, a.offering.Plan, task.Name,
					formatTrapUSD(mainList), other.modelName, formatTrapUSD(otherList),
					formatTrapBurnPct(mainBurnPct), formatTrapBurnPct(otherBurnPct),
					formatTrapRatio(ratio))
				warnings = append(warnings, TrapWarning{
					Rule:             TrapRuleStickerVsBurn,
					PlanID:           a.offering.Plan,
					OfferingID:       main.offering.ID,
					OtherOfferingID:  other.offering.ID,
					ModelID:          main.offering.Model,
					ModelName:        main.modelName,
					OtherModelID:     other.offering.Model,
					OtherModelName:   other.modelName,
					Task:             task.Name,
					Ratio:            ratio,
					ListCostUSD:      mainList,
					OtherListCostUSD: otherList,
					BurnPct:          mainBurnPct,
					OtherBurnPct:     otherBurnPct,
					Message:          message,
				})
			}
		}
	}

	// 3. dominated offering
	for i := range infos {
		a := &infos[i]
		if !a.metered || !a.hasAllowance {
			continue
		}
		var dominator *trapOfferingInfo
		for j := range infos {
			if i == j {
				continue
			}
			b := &infos[j]
			if b.offering.Plan != a.offering.Plan || b.offering.ID == a.offering.ID {
				continue
			}
			if !b.metered || !b.hasAllowance {
				continue
			}
			if !trapDominates(b, a, len(tasks)) {
				continue
			}
			if dominator == nil || b.offering.ID < dominator.offering.ID {
				dominator = b
			}
		}
		if dominator == nil {
			continue
		}
		message := fmt.Sprintf(
			"dominated offering: %s (%s) is dominated by %s by time-weighted list cost, allowance, and quality band across all task profiles; kept in catalog",
			a.modelName, a.offering.Plan, dominator.modelName)
		warnings = append(warnings, TrapWarning{
			Rule:            TrapRuleDominatedOffering,
			PlanID:          a.offering.Plan,
			OfferingID:      a.offering.ID,
			OtherOfferingID: dominator.offering.ID,
			ModelID:         a.offering.Model,
			ModelName:       a.modelName,
			OtherModelID:    dominator.offering.Model,
			OtherModelName:  dominator.modelName,
			Message:         message,
		})
	}

	// 4. Go Plus unit value
	const goPlanID = "opencode-go"
	const goPlusPlanID = "opencode-go-plus"
	goPlan := plansByID[goPlanID]
	plusPlan := plansByID[goPlusPlanID]
	if goPlan != nil && plusPlan != nil &&
		goPlan.PriceUSDMonth > 0 && plusPlan.PriceUSDMonth > 0 {
		goByModel := make(map[string]*trapOfferingInfo)
		plusByModel := make(map[string]*trapOfferingInfo)
		for i := range infos {
			info := &infos[i]
			var target map[string]*trapOfferingInfo
			switch info.offering.Plan {
			case goPlanID:
				target = goByModel
			case goPlusPlanID:
				target = plusByModel
			default:
				continue
			}
			existing, ok := target[info.offering.Model]
			if !ok || info.offering.ID < existing.offering.ID {
				target[info.offering.Model] = info
			}
		}
		for modelID, plusInfo := range plusByModel {
			goInfo, ok := goByModel[modelID]
			if !ok {
				continue
			}
			if !plusInfo.hasAllowance || !goInfo.hasAllowance {
				continue
			}
			plusUnit := plusInfo.allowance / plusPlan.PriceUSDMonth
			goUnit := goInfo.allowance / goPlan.PriceUSDMonth
			if !trapStrictLess(plusUnit, goUnit) {
				continue
			}
			ratio := plusUnit / goUnit
			message := fmt.Sprintf(
				"Go Plus unit value: %s Go Plus unit allowance is %s× Go (%s vs %s per plan dollar; allowance %s vs %s)",
				plusInfo.modelName, formatTrapRatio(ratio),
				formatTrapUSD(plusUnit), formatTrapUSD(goUnit),
				formatTrapUSD(plusInfo.allowance), formatTrapUSD(goInfo.allowance))
			warnings = append(warnings, TrapWarning{
				Rule:                  TrapRuleGoPlusUnitValue,
				PlanID:                goPlusPlanID,
				OtherPlanID:           goPlanID,
				OfferingID:            plusInfo.offering.ID,
				OtherOfferingID:       goInfo.offering.ID,
				ModelID:               modelID,
				ModelName:             plusInfo.modelName,
				OtherModelID:          modelID,
				OtherModelName:        goInfo.modelName,
				Ratio:                 ratio,
				AllowanceUSD:          plusInfo.allowance,
				OtherAllowanceUSD:     goInfo.allowance,
				UnitAllowanceUSD:      plusUnit,
				OtherUnitAllowanceUSD: goUnit,
				Message:               message,
			})
		}
	}

	// 5. offering flag (promo > training > unmetered priority)
	for i := range infos {
		info := &infos[i]
		reason := ""
		switch {
		case info.offering.Promo:
			reason = "promo"
		case info.offering.TrainOnData:
			reason = "training"
		case info.metered && !info.hasAllowance:
			reason = "unmetered"
		}
		if reason == "" {
			continue
		}
		message := fmt.Sprintf(
			"offering flag: %s (%s) is %s; excluded from automatic assignment",
			info.offering.ID, info.modelName, reason)
		warnings = append(warnings, TrapWarning{
			Rule:       TrapRuleOfferingFlag,
			PlanID:     info.offering.Plan,
			OfferingID: info.offering.ID,
			ModelID:    info.offering.Model,
			ModelName:  info.modelName,
			Reason:     reason,
			Message:    message,
		})
	}

	sort.SliceStable(warnings, func(i, j int) bool {
		return trapWarningLess(warnings[i], warnings[j])
	})
	return warnings
}

func trapDominates(dominator, dominated *trapOfferingInfo, taskCount int) bool {
	strict := false
	for ti := 0; ti < taskCount; ti++ {
		if !dominator.costOK[ti] || !dominated.costOK[ti] {
			return false
		}
		bCost := dominator.listCosts[ti]
		aCost := dominated.listCosts[ti]
		if !trapLessOrEqual(bCost, aCost) {
			return false
		}
		if trapStrictLess(bCost, aCost) {
			strict = true
		}
	}
	if !trapGreaterOrEqual(dominator.allowance, dominated.allowance) {
		return false
	}
	if trapStrictGreater(dominator.allowance, dominated.allowance) {
		strict = true
	}

	bMatched := dominator.bandMatched
	aMatched := dominated.bandMatched
	switch {
	case !bMatched && aMatched:
		return false
	case bMatched && !aMatched:
		strict = true
	case bMatched && aMatched:
		if dominator.bandIdx > dominated.bandIdx {
			return false
		}
		if dominator.bandIdx < dominated.bandIdx {
			strict = true
		}
		// Both unrated: band condition is true with no strict band improvement.
	}
	return strict
}

func sameTrapPriceSchedule(a, b catalog.PriceSchedule) bool {
	if !floatEqual(a.Base.Input, b.Base.Input) ||
		!floatEqual(a.Base.Output, b.Base.Output) ||
		!floatEqual(trapEffectiveCacheRead(a.Base), trapEffectiveCacheRead(b.Base)) {
		return false
	}
	if len(a.Windows) != len(b.Windows) {
		return false
	}
	for i := range a.Windows {
		wa, wb := a.Windows[i], b.Windows[i]
		if len(wa.Days) != len(wb.Days) {
			return false
		}
		for j := range wa.Days {
			if wa.Days[j] != wb.Days[j] {
				return false
			}
		}
		if wa.Start != wb.Start || wa.End != wb.End ||
			!floatEqual(wa.Multiplier, wb.Multiplier) {
			return false
		}
	}
	return true
}

func trapEffectiveCacheRead(base catalog.TokenPrices) float64 {
	if base.CacheRead != nil {
		return *base.CacheRead
	}
	return base.Input
}

func trapStrictLess(a, b float64) bool {
	return a < b && !floatEqual(a, b)
}

func trapStrictGreater(a, b float64) bool {
	return a > b && !floatEqual(a, b)
}

func trapLessOrEqual(a, b float64) bool {
	return a < b || floatEqual(a, b)
}

func trapGreaterOrEqual(a, b float64) bool {
	return a > b || floatEqual(a, b)
}

func trapWarningLess(a, b TrapWarning) bool {
	if trapRuleOrder(a.Rule) != trapRuleOrder(b.Rule) {
		return trapRuleOrder(a.Rule) < trapRuleOrder(b.Rule)
	}
	if a.PlanID != b.PlanID {
		return a.PlanID < b.PlanID
	}
	if a.Task != b.Task {
		return a.Task < b.Task
	}
	if a.OfferingID != b.OfferingID {
		return a.OfferingID < b.OfferingID
	}
	if a.OtherOfferingID != b.OtherOfferingID {
		return a.OtherOfferingID < b.OtherOfferingID
	}
	if a.OtherPlanID != b.OtherPlanID {
		return a.OtherPlanID < b.OtherPlanID
	}
	if a.Reason != b.Reason {
		return a.Reason < b.Reason
	}
	return false
}

func trapRuleOrder(rule string) int {
	switch rule {
	case TrapRuleSamePriceLowerAllowance:
		return 0
	case TrapRuleStickerVsBurn:
		return 1
	case TrapRuleDominatedOffering:
		return 2
	case TrapRuleGoPlusUnitValue:
		return 3
	case TrapRuleOfferingFlag:
		return 4
	default:
		return 5
	}
}

func formatTrapUSD(value float64) string {
	if value == 0 {
		value = 0
	}
	text := strconv.FormatFloat(value, 'f', 4, 64)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" || text == "-0" {
		return "$0"
	}
	return "$" + text
}

func formatTrapBurnPct(pct float64) string {
	if math.Abs(pct) < 1 {
		return fmt.Sprintf("%.4f%%", pct)
	}
	return fmt.Sprintf("%.6f%%", pct)
}

func formatTrapRatio(ratio float64) string {
	if ratio == 0 {
		ratio = 0
	}
	if math.Abs(ratio) >= 10 {
		return fmt.Sprintf("%.3f", ratio)
	}
	text := strconv.FormatFloat(ratio, 'f', 4, 64)
	text = strings.TrimRight(text, "0")
	text = strings.TrimRight(text, ".")
	if text == "" || text == "-0" {
		return "0"
	}
	return text
}
