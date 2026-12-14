# Terms are data; compare over a horizon

Status: deferred to v0.2. v0.1 is monthly-only and has no `term`/horizon field in the CLI or output.

v0.1 uses the plan's monthly price only. A longer term does not change the monthly allowance or burn.

v0.2 direction: plan terms (1/3/6/12 months) become **Billing terms**; `compare` takes an explicit **Horizon**, shows both the **Monthly equivalent** and the total cost for that horizon, and reports the unused commitment when a term is longer than the horizon. Allowances still reset monthly, so the term never changes burn.

Considered: separate plans per term (simpler schema but duplicates quota rules and drifts); monthly price plus a note (cannot answer the annual question); a single annual price field (cannot hold Go's 3/6/12-month terms).
