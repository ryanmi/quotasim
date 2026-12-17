# Release checklist — quotasim v0.1.0

This checklist documents how a v0.1.0 release is prepared and published.
Preparing this checklist does not execute any release action: no tag,
push, GitHub release, or artifact upload was performed with it.
Do not put tokens or secrets in this file or in the commands below.

## Pre-release checks (local)

- [ ] Working tree is clean (`git status --porcelain` shows nothing).
- [ ] Go 1.27.5 is the toolchain in use (`go version`); `go.mod` pins it.
- [ ] `gofmt -l .` produces no output.
- [ ] `go vet ./...` passes.
- [ ] `go test -count=1 ./...` passes (includes schema/embed and golden tests).
- [ ] `go run ./cmd/quotasim --help` shows the v0.1 scope, the six
      not-answered items, and the local `quality.yaml` note.
- [ ] `README.md` (both language sections), `NOTICE`, and `--help` agree:
      the repository distributes no third-party quality data, and users
      supply their own local `quality.yaml`.
- [ ] `LICENSE` and `NOTICE` carry the approved copyright line
      (`Copyright 2026 quotasim contributors`), and `THIRD_PARTY_NOTICES`
      reproduces the licenses/notices of the modules in `go.mod`.
- [ ] Version to release is `v0.1.0`.

If `goreleaser` is available locally (owner-verified install; see
"Owner decisions" below):

- [ ] `goreleaser check` passes.
- [ ] `goreleaser release --snapshot --clean` completes with no external
      side effects.
- [ ] `dist/` contains archives for the five targets
      (darwin/amd64, darwin/arm64, linux/amd64, linux/arm64, windows/amd64)
      plus `checksums.txt`.
- [ ] Each archive contains `README.md`, `LICENSE`, `NOTICE`, and
      `THIRD_PARTY_NOTICES` (and no quality data).
- [ ] `dist/` and binaries are deleted afterwards and never committed
      (`.gitignore` covers `/dist/`, `/quotasim`, `*.exe`).

## Owner-approved actions (not performed by this ticket)

Each of the following requires explicit owner approval before execution:

1. `git tag v0.1.0`
2. `git push`
3. `git push --tags`
4. `gh release create v0.1.0` uploading the `dist/` archives and
   `checksums.txt` (the GoReleaser release is a draft by configuration).
   By default, nothing is published to a package registry.
5. Post-release verification: download the published artifacts from the
   release page, verify them against `checksums.txt`, and smoke-test
   one binary (build-free: run `--help`, then the README quickstart).

## Local verification notes (2026-12-17)

- GoReleaser v2.20.6 was installed locally (owner-authorized) and
  `goreleaser release --snapshot --clean` succeeded, producing archives
  for all five targets plus `checksums.txt`; `sha256sum -c` passed and
  each archive contained `README.md`, `LICENSE`, `NOTICE`, and
  `THIRD_PARTY_NOTICES`.
- `goreleaser check` validates the configuration when a git remote is
  configured; in this repository without a remote it stops early with
  `scm releases: no remote configured to list refs from` before checking
  the config. A temporary clone with a GitHub-style origin validated the
  config successfully.
- Generated `dist/` output was removed after verification.

## Release record (v0.1.0)

- Repository created and published as `https://github.com/ryanmi/quotasim`
  (public); branch `main` pushed and first GitHub Actions `ci` run
  (50147593515) passed (`offline` job: formatting, vet, tests).
- `v0.1.0` tagged on commit `7baa5fe` and pushed; real release artifacts
  were built with `goreleaser release --clean --skip=publish` using
  GoReleaser v2.20.6.
- GitHub release published: https://github.com/ryanmi/quotasim/releases/tag/v0.1.0
  with five platform archives and `checksums.txt`.
- Post-release verification: downloaded all six assets from the release
  page; `sha256sum -c checksums.txt` passed; Linux amd64 archive binary
  passed `--help` plus isolated-HOME `init --preset typical --yes` →
  `compare --allow-unrated` → `rank --task hard --allow-unrated`.
- Local `dist/` output was removed after release.

## Owner decision items

- **goreleaser**: v2.20.6 is installed locally and both snapshot and
  tagged release builds passed (see notes above). The configuration uses
  `archives.formats` and `format_overrides.formats`, which are valid in
  GoReleaser v2.6+; keep v2.6 or newer (or adapt those fields if an
  older v2 release is ever used).
- **30-second GIF**: not provided; non-blocking for v0.1.0. If provided
  later, add the link to `README.md` (do not commit large binaries
  without approval).
- **GitHub remote / CI**: resolved for v0.1.0 — repository
  `ryanmi/quotasim` created (public), `origin` configured, and the first
  GitHub Actions `ci` run passed.
- **LICENSE copyright holder**: owner-decided as
  `Copyright 2026 quotasim contributors`; applied to `LICENSE` and
  `NOTICE`.
- **NOTICE dependency inventory**: owner-approved per-dependency license
  inventory in `THIRD_PARTY_NOTICES`, included in release archives.
