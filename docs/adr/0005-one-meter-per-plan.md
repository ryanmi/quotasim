# One meter per plan, allowance as the denominator

The three quota mechanisms in the spec — shared pool percent, dollar pool, and pay-as-you-go — are the same arithmetic: burn = list cost ÷ allowance, summed on a plan-level monthly meter. v0.1 therefore models one meter per plan (100% per month), a per-offering allowance, percent-based window limits, and an overage policy; PAYG is a plan with no meter. This removes `quota.type` branches: a new plan is data, not a new code path. Multi-meter plans (independent per-model quotas) and non-USD units are deferred until a real plan requires them.

Considered: keeping three typed quota variants (self-describing YAML but a forked core); multi-meter from day one (future-proof but too heavy for v0.1).
