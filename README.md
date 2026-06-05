# docsctl

Documentation generation from git history — release notes, changelog, AGENTS.md.

Part of the `release_notes_automation` pipeline.

## Install

```sh
make install   # installs to ~/.local/bin/docsctl
```

## Commands

| Command | Description |
|---------|-------------|
| `release-notes` | Generate release notes (previous tag → HEAD) |
| `changelog` | Generate full CHANGELOG from all tags |
| `agents` | Generate AGENTS.md from git metadata |
| `diag` | Preflight check for required tools |
| `cheatsheet` | Quick-reference card |

Every command accepts `--json` for structured output.

## JSON Contract

All commands emit a consistent envelope when `--json` is passed:

```json
{"schema_version":"1","verdict":"pass","result":{...}}
{"schema_version":"1","verdict":"fail","error":{"code":"...","message":"...","suggestion":"..."}}
```

## Exit Codes

| Code | Meaning |
|------|---------|
| 0 | Success |
| 1 | Failure |
| 2 | Usage error |
| 3 | Not found |

## Quick Examples

```sh
# Release notes for current repo
docsctl release-notes

# Release notes between specific refs, JSON output
docsctl release-notes --from v1.0.0 --to v1.1.0 --json

# Generate and write CHANGELOG.md
docsctl changelog --write

# Generate and write AGENTS.md
docsctl agents --write

# Preflight check
docsctl diag --json
```

## Module Structure

```
docsctl/
├── go.work
├── Makefile
├── cmd/docsctl/
│   ├── go.mod          (github.com/dallaslabs/docsctl/cmd)
│   └── main.go         (Cobra root + all commands)
└── pkg/docsctl/
    ├── go.mod          (github.com/dallaslabs/docsctl/pkg)
    └── core.go         (business logic, pure functions)
```

## Development

```sh
make build   # compile
make test    # run tests
make fmt     # format
make vet     # vet
make clean   # remove bin/
```
