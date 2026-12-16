package domain

import (
	"fmt"
	"time"

	"quotasim/internal/catalog"
)

const staleAfterDays = 30

// CatalogFreshness is the result of evaluating catalog date-based freshness
// rules against a clock. Offerings contains only unexpired offerings in their
// original order; Warnings holds the stale/expired/promo-expiry warnings in
// the fixed CLI display order. The input documents are never modified.
type CatalogFreshness struct {
	Offerings *catalog.Offerings
	Warnings  []string
}

// EvaluateCatalogFreshness applies the v0.1 freshness rules:
//   - verified_at more than 30 days before now's UTC date emits a stale warning
//     for retained plans and offerings;
//   - effective_until strictly before now's UTC date excludes the offering from
//     the returned Offerings and emits a warning for retained plans;
//   - promo offerings with a nil effective_until emit an expiry-not-published
//     warning for retained plans.
//
// Warning order is: stale plans (plans order), stale offerings (offerings
// order), expired offerings (offerings order), promo-no-expiry offerings
// (offerings order). All dates are parsed strictly as YYYY-MM-DD in UTC.
func EvaluateCatalogFreshness(
	plans *catalog.Plans,
	offerings *catalog.Offerings,
	now time.Time,
	retainedPlanIDs map[string]bool,
) (CatalogFreshness, error) {
	nowUTC := now.UTC()
	nowDate := time.Date(nowUTC.Year(), nowUTC.Month(), nowUTC.Day(), 0, 0, 0, 0, time.UTC)

	isRetained := func(planID string) bool {
		return retainedPlanIDs[planID]
	}
	parseDate := func(kind, owner, field, value string) (time.Time, error) {
		parsed, err := time.Parse("2006-01-02", value)
		if err != nil {
			return time.Time{}, fmt.Errorf("%s %q: invalid %s %q: %w", kind, owner, field, value, err)
		}
		return parsed, nil
	}

	stalePlans := make([]string, 0)
	staleOfferings := make([]string, 0)
	expiredOfferings := make([]string, 0)
	promoNoExpiry := make([]string, 0)

	if plans != nil {
		for _, plan := range plans.Plans {
			verifiedAt, err := parseDate("plan", plan.ID, "verified_at", plan.VerifiedAt)
			if err != nil {
				return CatalogFreshness{}, err
			}
			if isRetained(plan.ID) && nowDate.Sub(verifiedAt) > staleAfterDays*24*time.Hour {
				stalePlans = append(stalePlans, fmt.Sprintf(
					"price data may be stale: plan %s verified_at %s", plan.ID, plan.VerifiedAt))
			}
		}
	}

	effective := make([]catalog.Offering, 0)
	if offerings != nil {
		effective = make([]catalog.Offering, 0, len(offerings.Offerings))
		for _, offering := range offerings.Offerings {
			verifiedAt, err := parseDate("offering", offering.ID, "verified_at", offering.VerifiedAt)
			if err != nil {
				return CatalogFreshness{}, err
			}
			if isRetained(offering.Plan) && nowDate.Sub(verifiedAt) > staleAfterDays*24*time.Hour {
				staleOfferings = append(staleOfferings, fmt.Sprintf(
					"price data may be stale: offering %s verified_at %s", offering.ID, offering.VerifiedAt))
			}

			expired := false
			if offering.EffectiveUntil != nil {
				until, err := parseDate("offering", offering.ID, "effective_until", *offering.EffectiveUntil)
				if err != nil {
					return CatalogFreshness{}, err
				}
				if until.Before(nowDate) {
					expired = true
					if isRetained(offering.Plan) {
						expiredOfferings = append(expiredOfferings, fmt.Sprintf(
							"offering %s expired on %s; excluded", offering.ID, *offering.EffectiveUntil))
					}
				}
			}
			if expired {
				continue
			}
			effective = append(effective, offering)
			if isRetained(offering.Plan) && offering.Promo && offering.EffectiveUntil == nil {
				promoNoExpiry = append(promoNoExpiry, fmt.Sprintf(
					"offering %s is promo; expiry not published", offering.ID))
			}
		}
	}

	warnings := make([]string, 0, len(stalePlans)+len(staleOfferings)+len(expiredOfferings)+len(promoNoExpiry))
	warnings = append(warnings, stalePlans...)
	warnings = append(warnings, staleOfferings...)
	warnings = append(warnings, expiredOfferings...)
	warnings = append(warnings, promoNoExpiry...)

	return CatalogFreshness{
		Offerings: &catalog.Offerings{Offerings: effective},
		Warnings:  warnings,
	}, nil
}
