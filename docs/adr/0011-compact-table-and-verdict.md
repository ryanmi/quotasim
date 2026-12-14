# Default to a compact table plus one verdict

`compare` prints the verdict first, then a compact table of v0.1 setups (`plan`, actual $/month, fit, bottleneck, assignment). There is no `term` column in v0.1. `--explain` expands per-task list/burn/effective cost, the selected quality evidence, and the window math; `--json` emits the same data for scripts.

The verdict follows the dual rule from the PAYG decision: it reports both "cheapest point estimate" (which may be Console PAYG) and "cheapest fitting subscription"; the primary human recommendation is the subscription when one fits, otherwise PAYG with a warning. `rank` uses the same table grammar, sorts by effective cost per task, shows list/burn/effective plus the selected harness, and reserves `--all` for unrated and quality-excluded models. The default stays to one screen for weekly use while keeping every number auditable.

Considered: detailed per-plan reports (too noisy for weekly use); recommendation-only output (hides traps such as Go Plus's worse allowance per dollar); JSON by default (script-first, not human-first).
