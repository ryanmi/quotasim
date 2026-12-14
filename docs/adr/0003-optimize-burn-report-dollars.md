# Optimize burn, report dollars

Within a plan the monthly fee is sunk, so the optimizer's objective is **Burn** (`burn_fraction = list cost ÷ allowance`), not sticker price: a model with a lower list price but a much smaller allowance can consume more capacity. `rank` reports list cost, burn (`burn_pct = 100 × burn_fraction`), and **Effective cost** (`plan_price × burn_fraction`) side by side; `compare` uses **Actual cost** and **Fit**, not the full-pool effective number. For pay-as-you-go, where there is no allowance, the objective is list cost and actual cost is `Σ per_month × list_cost`.

Considered: sorting by list price (intuitive but systematically picks low-allowance models); sorting by effective cost alone (same ordering as burn within a plan, but hides the capacity constraint); optimizing total out-of-pocket with deliberate overflow (more realistic but needs overage rules first).
