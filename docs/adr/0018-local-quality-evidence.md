# Load quality evidence from a local user-supplied file

Status: accepted (2026-12-14). v0.1 keeps the single-benchmark quality contract from ADR-0002/0014, but does not embed or distribute third-party benchmark scores; users supply a local quality file (default `~/.config/quotasim/quality.yaml`, override `--quality FILE`).

Artificial Analysis Terms of Use (revised 2026-09-15) grant only personal, noncommercial use and prohibit copying, reproducing, and distributing site content (§2.1, §2.2(a)/(d)). Embedding AA Coding Agent Index v2.1 scores in an Apache-2.0 repository would redistribute them. Alternatives reviewed did not fit v0.1: AA data cannot be redistributed; BenchLM is CC BY-NC 4.0 and deferred to v0.2 (ADR-0017); open benchmarks such as SWE-bench, Terminal-Bench and LiveCodeBench do not provide a ready, uniformly harnessed coding-agent index covering the 31 Go chat models, and producing one would exceed the four-week scope.

v0.1 therefore keeps `schema/quality.schema.json` and the `aa-coding-agent@2.1` contract, loads quality evidence from a local file, ships no production quality data, and warns with all models unrated when the default file is missing (`--allow-unrated` remains available). Test fixtures keep synthetic/example values only; README documents that users supply their own quality data under their source's terms.

Considered: shipping AA scores (rejected: violates Terms of Use); obtaining a license first (allowed later; local-file path remains compatible); switching to BenchLM or an open benchmark (rejected: license/coverage/harness/scope); runtime fetch (rejected: offline requirement and license).
