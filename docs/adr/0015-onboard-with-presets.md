# Onboard with presets and a short wizard

A first run must produce a meaningful comparison without asking the user to hand-write the full workload schema. `init` offers three **Workload presets** (light, typical, heavy), asks at most four questions (timezone/active hours, daily tasks per workday, hard tasks per month, optional peak counts), and writes a commented workload. It does not ask which plan to buy; that is `compare`'s job, and there is no `default_plan` field in v0.1.

Presets: light = 100 daily + 8 hard per month; typical = 300 + 25; heavy = 800 + 60. Token profiles: daily 40k input / 6k output / 70% cache; hard 120k input / 20k output / 50% cache. The wizard converts workday counts with a documented **22 workdays/month**; `--preset` uses the monthly counts directly and skips the questions. `--yes` accepts defaults.

The system timezone is used only if it resolves to a valid IANA zone; otherwise `init` prompts or falls back to UTC. The Windows build imports `time/tzdata`. It refuses to overwrite an existing workload without `--force`, writes atomically, and prints the next step. Peak scenarios stay optional; without them `compare` reports `fit=unknown` for 5h/weekly, not unconditional fit.

Considered: a static example file (first run can be wildly wrong), hand-written config only (high friction), usage import (accurate but deferred to v0.2).
