# docsctl — agent guidance

Go CLI that generates documentation from git history (release notes,
CHANGELOG.md, AGENTS.md). Default branch: `main`.
Module path: `github.com/dallaslabs/docsctl/{cmd,pkg}`.

## Workspace layout

Multi-module Go workspace (`go.work`, Go 1.26.3):

- `cmd/docsctl/main.go` — cobra root + all 5 commands (`release-notes`,
  `changelog`, `agents`, `diag`, `cheatsheet`). It **imports `pkg/docsctl`**
  and calls into it for the work; command wiring only lives in `main.go`.
- `pkg/docsctl/core.go` — business logic (git-history parsing, doc generation).
- Cobra v1.8.1 is the only external dependency.

## Commands

Use the Makefile, never raw `go` at repo root:

```
make build    # compiles bin/docsctl (injects main.Version via -ldflags)
make install  # build + copy to ~/.local/bin/docsctl
make test     # go test ./... -v in pkg then cmd
make fmt / vet
make clean    # rm -rf bin/
```

## Gotchas

- The Makefile injects `-X main.Version=$(VERSION)` (git describe), but
  `main.go` currently declares no `Version` variable — the injection is a
  no-op until one is added.
- `release-notes` defaults: `--from` = previous tag, `--to` = HEAD,
  `--path` = `.`. `changelog`/`agents` support `--write` to emit
  CHANGELOG.md / AGENTS.md instead of stdout.
- Everything shells out to `git` in `--path`; commands are read-only except
  `--write`.
- Universal JSON envelope: `{"schema_version":"1","verdict":"pass|fail",...}`;
  every command has `--json`.
- No test files exist yet (`make test` passes trivially).