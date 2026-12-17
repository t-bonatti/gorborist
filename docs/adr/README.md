# Architecture Decision Records (ADRs)

Lightweight log of significant architectural and safety decisions made for **gorborist**.

| ADR | Title | Status | Date |
|---|---|---|---|
| [0001](0001-orphan-only-deletion.md) | Restrict Worktree Deletion Strictly to Orphaned Conversations | Accepted | 2026-12-14 |
| [0002](0002-read-only-antigravity-configs.md) | Keep Antigravity Internal Configuration Files Strictly Read-Only | Accepted | 2026-12-14 |
| [0003](0003-git-only-worktree-deletion.md) | Delegate Worktree Deletion Exclusively to Git (No `os.RemoveAll` Fallback) | Accepted | 2026-12-15 |
