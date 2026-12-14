# AGENTS.md

## Agent skills

- Implementation flow: `docs/agents/implementation-flow.md` (roles, tracker, review gate, red lines, abort/deploy handling)
- Orchestrator bindings: `docs/agents/orchestrator.json`
- Tickets: `tickets.md` (local markdown, dependency order)

## Repo facts

- `quotasim` v0.1 — local-first CLI that simulates an AI usage workload against AI plans.
- Slogan: "Simulate your AI plan before you pay for it."
- Source of truth: `SPEC.md`, `CONTEXT.md` (glossary), `docs/adr/`.
- Go 1.27.5 at `~/.local/bin/go`; verify with `gofmt -l .`, `go vet ./...`, `go test ./...`.
- v0.1 scope is OpenCode Go / Go Plus / Console PAYG + 31 Go chat models + single AA benchmark;
  v0.2 items are listed in `SPEC.md` §2 and §13.
- Do not `git push` without owner approval; the catalog snapshot is offline/manual (no runtime fetch).
