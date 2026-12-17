# Security Policy

## Reporting a Vulnerability

If you discover a security vulnerability in **gorborist** (such as path traversal, unsafe deletion, command injection, or credential/data exposure), please **do not** open a public GitHub issue.

Instead, report it privately using GitHub Security Advisories:

https://github.com/t-bonatti/gorborist/security/advisories/new

Please include:
- A description of the issue and its potential impact.
- Steps to reproduce or a minimal proof of concept.
- Your OS and Go version (`go version`).

We will acknowledge receipt and work on a fix promptly.

## Security & Safety Design

`gorborist` follows defense-in-depth principles documented in [docs/adr/](docs/adr/README.md):
- Strictly restricts deletion to orphaned worktrees validated inside the Antigravity worktrees root (rejecting symlinks and path traversal).
- Delegates worktree removal exclusively to `git worktree remove` (never `os.RemoveAll`).
- Treats all Antigravity internal databases and configuration files as strictly read-only.
