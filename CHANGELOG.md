# Changelog

Reconstructed from git history on 2026-12-13.

## Unreleased

## 2026-06

- Initial commit (`bee7e6d`): docsctl CLI skeleton —
  - Cobra CLI with JSON envelope output; `cmd/` layer calls the
    `pkg/docsctl` library.
  - `release-notes` — generate release notes from previous tag → HEAD
    (`--from`/`--to`/`--tag` refs).
  - `changelog` — generate full CHANGELOG from all tags, `--write` support.
  - `agents` — generate AGENTS.md from git metadata, `--write` support.
  - `diag` preflight tool checks and `cheatsheet` quick reference.
  - Makefile with build (version ldflags)/install/test/fmt/vet/clean targets.