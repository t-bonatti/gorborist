# Contributing to gorborist

Thank you for your interest in contributing to **gorborist**!

## Prerequisites

- **Go 1.27+**
- **Git**
- **golangci-lint v2** (for linting and formatting)

## Architectural & Safety Principles

Before proposing changes that touch deletion logic or Antigravity internal files, please read our [Architecture Decision Records](docs/adr/README.md). In particular:

- Only **orphaned** worktrees may be deleted ([ADR-0001](docs/adr/0001-orphan-only-deletion.md)).
- Antigravity internal databases and project configs are strictly **read-only** ([ADR-0002](docs/adr/0002-read-only-antigravity-configs.md)).
- Removals are delegated exclusively to **Git** — no `os.RemoveAll` fallback ([ADR-0003](docs/adr/0003-git-only-worktree-deletion.md)).

## Local Development

```bash
# Run tests with the race detector
go test -race -v ./...

# Format and lint
golangci-lint fmt
golangci-lint run ./...

# Check for known vulnerabilities
go run golang.org/x/vuln/cmd/govulncheck@latest ./...

# Build binary
go build -o gorborist .
```

## Pull Requests

1. Fork the repository and create a focused branch from `main`.
2. Add or update unit tests for any behavioral change.
3. Ensure `go test -race ./...` and `golangci-lint run ./...` pass with zero issues.
4. Keep commits clear and concise (Conventional Commits style is preferred).
5. Open a pull request describing the motivation and any trade-offs.
