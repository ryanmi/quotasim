package domain

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"quotasim/internal/catalog"
)

func stringPtr(value string) *string {
	return &value
}

func freshnessPlan(id, verifiedAt string) catalog.Plan {
	return catalog.Plan{
		ID:            id,
		Name:          id,
		Vendor:        "Synthetic",
		PriceUSDMonth: 10,
		Overage:       "block",
		SourceURL:     "https://example.test/quotasim/plan",
		VerifiedAt:    verifiedAt,
	}
}

func freshnessOffering(id, planID string, verifiedAt string, promo bool, effectiveUntil *string) catalog.Offering {
	return catalog.Offering{
		ID:             id,
		Model:          "model",
		Plan:           planID,
		Provider:       "synthetic",
		VerifiedAt:     verifiedAt,
		Promo:          promo,
		EffectiveUntil: effectiveUntil,
	}
}

func TestEvaluateCatalogFreshnessBoundariesAndOrder(t *testing.T) {
	now := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	plans := &catalog.Plans{Plans: []catalog.Plan{
		freshnessPlan("plan-thirty-days", "2026-11-14"),
		freshnessPlan("plan-thirty-one-days", "2026-11-13"),
	}}
	offerings := &catalog.Offerings{Offerings: []catalog.Offering{
		// Stale and expired: both warnings apply, and the offering is excluded.
		freshnessOffering("p/expired-stale", "plan-thirty-one-days", "2026-11-13", false, stringPtr("2026-12-13")),
		// Exactly 30 days is not stale; expiry on the current UTC date is not expired.
		freshnessOffering("p/same-day", "plan-thirty-one-days", "2026-11-14", false, stringPtr("2026-12-14")),
		// Stale offering with a future expiry stays in the effective offerings.
		freshnessOffering("p/future-expiry", "plan-thirty-days", "2026-11-13", false, stringPtr("2026-12-15")),
		// Promo without an expiry is kept and warns.
		freshnessOffering("p/promo-nil", "plan-thirty-days", "2026-11-14", true, nil),
		// Promo with a published, unexpired expiry does not warn.
		freshnessOffering("p/promo-dated", "plan-thirty-days", "2026-11-14", true, stringPtr("2026-12-14")),
		// Non-promo with nil expiry does not warn.
		freshnessOffering("p/plain-nil", "plan-thirty-days", "2026-11-14", false, nil),
		// Expired promo reports expiry only, not promo-no-expiry.
		freshnessOffering("p/expired-promo", "plan-thirty-one-days", "2026-11-14", true, stringPtr("2026-12-13")),
	}}
	retained := map[string]bool{
		"plan-thirty-days":     true,
		"plan-thirty-one-days": true,
	}

	beforeOfferings, err := json.Marshal(offerings)
	if err != nil {
		t.Fatalf("marshal offerings before: %v", err)
	}
	beforePlans, err := json.Marshal(plans)
	if err != nil {
		t.Fatalf("marshal plans before: %v", err)
	}

	got, err := EvaluateCatalogFreshness(plans, offerings, now, retained)
	if err != nil {
		t.Fatalf("EvaluateCatalogFreshness: %v", err)
	}

	wantWarnings := []string{
		"price data may be stale: plan plan-thirty-one-days verified_at 2026-11-13",
		"price data may be stale: offering p/expired-stale verified_at 2026-11-13",
		"price data may be stale: offering p/future-expiry verified_at 2026-11-13",
		"offering p/expired-stale expired on 2026-12-13; excluded",
		"offering p/expired-promo expired on 2026-12-13; excluded",
		"offering p/promo-nil is promo; expiry not published",
	}
	if !reflect.DeepEqual(got.Warnings, wantWarnings) {
		t.Errorf("warnings = %#v\nwant = %#v", got.Warnings, wantWarnings)
	}

	gotIDs := make([]string, 0, len(got.Offerings.Offerings))
	for _, offering := range got.Offerings.Offerings {
		gotIDs = append(gotIDs, offering.ID)
	}
	wantIDs := []string{
		"p/same-day",
		"p/future-expiry",
		"p/promo-nil",
		"p/promo-dated",
		"p/plain-nil",
	}
	if !reflect.DeepEqual(gotIDs, wantIDs) {
		t.Errorf("effective offering IDs = %#v, want %#v", gotIDs, wantIDs)
	}

	afterOfferings, err := json.Marshal(offerings)
	if err != nil {
		t.Fatalf("marshal offerings after: %v", err)
	}
	afterPlans, err := json.Marshal(plans)
	if err != nil {
		t.Fatalf("marshal plans after: %v", err)
	}
	if string(beforeOfferings) != string(afterOfferings) {
		t.Errorf("EvaluateCatalogFreshness mutated input offerings\nbefore: %s\nafter:  %s",
			beforeOfferings, afterOfferings)
	}
	if string(beforePlans) != string(afterPlans) {
		t.Errorf("EvaluateCatalogFreshness mutated input plans\nbefore: %s\nafter:  %s",
			beforePlans, afterPlans)
	}
}

func TestEvaluateCatalogFreshnessUsesUTCDate(t *testing.T) {
	// 2026-12-14 20:00 UTC-7 is 2026-12-15 03:00 UTC.
	now := time.Date(2026, time.December, 14, 20, 0, 0, 0, time.FixedZone("UTC-7", -7*60*60))
	plans := &catalog.Plans{Plans: []catalog.Plan{
		freshnessPlan("p", "2026-11-14"),
	}}
	offerings := &catalog.Offerings{Offerings: []catalog.Offering{
		freshnessOffering("p/until-local-date", "p", "2026-11-14", false, stringPtr("2026-12-14")),
		freshnessOffering("p/until-utc-date", "p", "2026-11-14", false, stringPtr("2026-12-15")),
	}}
	got, err := EvaluateCatalogFreshness(plans, offerings, now, map[string]bool{"p": true})
	if err != nil {
		t.Fatalf("EvaluateCatalogFreshness: %v", err)
	}
	wantWarnings := []string{
		"price data may be stale: plan p verified_at 2026-11-14",
		"price data may be stale: offering p/until-local-date verified_at 2026-11-14",
		"price data may be stale: offering p/until-utc-date verified_at 2026-11-14",
		"offering p/until-local-date expired on 2026-12-14; excluded",
	}
	if !reflect.DeepEqual(got.Warnings, wantWarnings) {
		t.Errorf("warnings = %#v, want %#v", got.Warnings, wantWarnings)
	}
	if len(got.Offerings.Offerings) != 1 || got.Offerings.Offerings[0].ID != "p/until-utc-date" {
		t.Errorf("effective offerings = %#v, want only p/until-utc-date", got.Offerings.Offerings)
	}
}

func TestEvaluateCatalogFreshnessRetainedPlanFiltering(t *testing.T) {
	now := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	plans := &catalog.Plans{Plans: []catalog.Plan{
		freshnessPlan("retained", "2026-11-13"),
		freshnessPlan("other", "2026-11-13"),
	}}
	offerings := &catalog.Offerings{Offerings: []catalog.Offering{
		freshnessOffering("retained/expired", "retained", "2026-11-13", false, stringPtr("2026-12-13")),
		freshnessOffering("other/expired", "other", "2026-11-14", false, stringPtr("2026-12-13")),
		freshnessOffering("retained/promo", "retained", "2026-12-14", true, nil),
		freshnessOffering("other/stale", "other", "2026-11-13", false, nil),
		freshnessOffering("other/promo", "other", "2026-12-14", true, nil),
	}}
	got, err := EvaluateCatalogFreshness(plans, offerings, now, map[string]bool{"retained": true})
	if err != nil {
		t.Fatalf("EvaluateCatalogFreshness: %v", err)
	}
	wantWarnings := []string{
		"price data may be stale: plan retained verified_at 2026-11-13",
		"price data may be stale: offering retained/expired verified_at 2026-11-13",
		"offering retained/expired expired on 2026-12-13; excluded",
		"offering retained/promo is promo; expiry not published",
	}
	if !reflect.DeepEqual(got.Warnings, wantWarnings) {
		t.Errorf("warnings = %#v, want %#v", got.Warnings, wantWarnings)
	}
	effectiveIDs := make([]string, 0, len(got.Offerings.Offerings))
	for _, offering := range got.Offerings.Offerings {
		effectiveIDs = append(effectiveIDs, offering.ID)
	}
	wantIDs := []string{"retained/promo", "other/stale", "other/promo"}
	if !reflect.DeepEqual(effectiveIDs, wantIDs) {
		t.Errorf("effective offerings = %#v, want %#v", effectiveIDs, wantIDs)
	}
}

func TestEvaluateCatalogFreshnessInvalidDates(t *testing.T) {
	now := time.Date(2026, time.December, 14, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		plans     *catalog.Plans
		offerings *catalog.Offerings
	}{
		{
			name: "plan verified_at",
			plans: &catalog.Plans{Plans: []catalog.Plan{
				freshnessPlan("p", "2026-13-40"),
			}},
			offerings: &catalog.Offerings{},
		},
		{
			name: "offering verified_at",
			plans: &catalog.Plans{Plans: []catalog.Plan{
				freshnessPlan("p", "2026-12-14"),
			}},
			offerings: &catalog.Offerings{Offerings: []catalog.Offering{
				freshnessOffering("p/o1", "p", "not-a-date", false, nil),
			}},
		},
		{
			name: "offering effective_until",
			plans: &catalog.Plans{Plans: []catalog.Plan{
				freshnessPlan("p", "2026-12-14"),
			}},
			offerings: &catalog.Offerings{Offerings: []catalog.Offering{
				freshnessOffering("p/o2", "p", "2026-12-14", false, stringPtr("2026-12-14T00:00:00Z")),
			}},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := EvaluateCatalogFreshness(tc.plans, tc.offerings, now, map[string]bool{"p": true})
			if err == nil {
				t.Fatal("EvaluateCatalogFreshness accepted invalid date")
			}
			if !strings.Contains(err.Error(), "invalid") {
				t.Errorf("error = %v, want invalid date context", err)
			}
		})
	}
}
