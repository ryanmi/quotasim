# Embed the catalog; override with --catalog

v0.1 embeds the price/model catalog in the binary with `go:embed` and supports `--catalog DIR` for a local checkout; third-party quality evidence is not embedded and is supplied via a local quality file (ADR-0018). This keeps the tool offline, reproducible, and single-binary; price updates ship with releases, and the 30-day staleness warning nudges upgrades. Community PRs change YAML, CI validates the schema and golden tests. A network catalog updater is deferred to v0.2, once the schema and release process are stable.

Considered: `catalog update` from a GitHub release (fresh data without a binary upgrade, but network, cache, checksum, and supply-chain complexity); runtime fetch from GitHub raw (fragile and offline-hostile); a separate module or OCI artifact (too heavy for v0.1).
