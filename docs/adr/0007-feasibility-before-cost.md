# Rank by feasibility, then actual cost

Status: v0.1 implements blocked-subscription exclusion plus the Console PAYG plan baseline; payg overflow, fallback pricing, and least-bad blocked setups are v0.2.

v0.1: a subscription setup is eligible for the primary recommendation only when its checked limits fit; `fit=unknown` (monthly fits, no peak scenario) may be recommended with an explicit warning, never as unconditional fit. A blocked subscription is diagnostic-only. PAYG is a separate plan with no meter; it is feasible only when every task has an eligible Console offering, so it is not a guaranteed fallback. v0.1 does not price overflow.

v0.2 direction: `payg` overflow becomes eligible with **Actual cost** = plan price + overflow priced at the **Fallback** offering; monthly overflow is priced exactly, window overflow is flagged with a per-window cost and not extrapolated without a frequency input; if every setup blocks, the least-bad one is shown with a warning.

Considered: pure total-cost ranking (can recommend a plan that blocks); fit-only (drops the Console PAYG baseline); upgrade-only (ignores the pay-as-you-go plan).
