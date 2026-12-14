# Grade quality evidence by source, not one benchmark

Status: deferred to v0.2. v0.1 uses one selected AA Coding Agent Index record per model/offering (ADR-0002), supplied via a local quality file rather than embedded (ADR-0018).

No single benchmark covers the Go catalog: the Artificial Analysis Coding Agent Index covers roughly 12 of the 31 chat models, and only 3 under the OpenCode harness. BenchLM is an aggregator; its Overall covers 24/31, its Coding composite 18/31, and individual coding/agentic rows 29/31, but switching to its Coding composite makes Kimi K3.1 Pro unrated and DeepSeek V4.1 Flash hard-eligible, flipping the 2026-12 conclusion.

v0.2 direction: store multiple **Quality evidence** records per model/offering (benchmark, version, variant, harness, score, source, date) and let a task's quality floor accept `any_of` benchmark-band pairs with an evidence policy. Supported evidence (benchmark-run or independent) can satisfy a floor; estimated evidence (lab-reported, third-party, carried) needs explicit opt-in. Output shows the evidence source and the cost of the nearest excluded candidate. Bands remain frozen per benchmark version; vendor and user scores are never labeled independent. BenchLM is the planned provider, with CC BY-NC 4.0 attribution and no runtime fetch.

Considered: strict single benchmark (two-thirds of the catalog unrated), one composite score (mixes incomparable benchmarks), manual per-model eligibility (subjective and stale).
