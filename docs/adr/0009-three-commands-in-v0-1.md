# Three commands in v0.1; simulate is a view

The spec conflicts: §5 limits v0.1 to `init`, `compare`, and `rank`, while §7 puts `simulate` in the v0.1.0 milestone. v0.1 ships the three commands. `compare` reports each setup's monthly burn, window fit, bottleneck, and actual cost; `rank` reports per-task diagnostics. A separate `simulate` command would add output, golden-test, and documentation surface without new computation. It becomes meaningful in v0.2, when imported usage can drive a day-by-day projection.

Considered: four commands (matches §7 but tightens the four-week box); compare-only (smaller, but poor discoverability); the full spec including `whatif` and `import` (unrealistic for the first release).
