# Check windows with peak scenarios, not a simulated calendar

Go's 5-hour and weekly limits are percentages of the monthly allowance, so monthly totals alone cannot tell whether a window binds. Simulating a calendar would add active-day, session, and burst knobs whose values are guesses, and would make golden tests unstable. v0.1 instead accepts an optional **Peak scenario** (the busiest 5-hour block and busiest week, as task counts) and checks the worst-case burn against each limit; when no peak is given, it reports the **Window capacity** for each task type instead of inventing a timeline. The monthly check still uses monthly counts.

Considered: a full schedule simulation (more realistic exhaustion dates, but fake precision); monthly-only checks (simpler, but hides the constraint that actually bites); importing real usage (accurate, but deferred to v0.2).
