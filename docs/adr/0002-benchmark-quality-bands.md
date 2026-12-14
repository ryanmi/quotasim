# Generate eligibility from benchmark quality bands

Status: v0.1 uses one selected AA Coding Agent Index record per model/offering (loaded from a local user-supplied quality file, ADR-0018); multi-benchmark `any_of` is v0.2 (ADR-0014).

Manual per-task candidate lists are subjective, stale, and blind to new models; letting the optimizer choose from every model is worse, because a cheap model that cannot do the task wins on burn. v0.1 therefore stores one **selected** quality evidence record per model/offering (benchmark, version, variant, harness, score, source, date), lets a task type declare a quality floor, and generates the eligible set from fixed score bands pinned to one benchmark version. The selection is explicit—exact variant, preferably the OpenCode harness, otherwise one reviewed record; never a silent maximum. Unrated models are excluded from auto-assignment by default but remain visible; output reports the cheapest excluded candidate and how much more the selected model costs, so the quality judgment stays visible.

Considered: manual candidate lists (auditable but subjective and stale); relative percentile bands (adapt to new models but recommendations churn when the catalog grows); no quality gate (maximally automatic but useless for hard tasks).
