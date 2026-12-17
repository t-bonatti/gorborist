# ADR-0003: Delegate Worktree Deletion Exclusively to Git (No `os.RemoveAll` Fallback)

- **Status:** Accepted
- **Date:** 2026-12-15

## Context

Previously, `gorborist` attempted `git worktree remove --force` and, if Git failed or the main repository could not be found, fell back to calling `os.RemoveAll(worktreePath)` directly on the filesystem.

While an `os.RemoveAll` fallback can remove leftover directories whose main repository was already deleted or whose Git metadata is broken, running recursive filesystem deletion as a fallback when `git worktree remove` fails carries a high blast radius:
- If Git refuses to remove a directory due to an unexpected state, permission issue, or misresolved path, bypassing Git with `rm -rf`-style deletion undermines Git's own safety guarantees.
- For an open-source tool operating on developer machines, being able to guarantee that `gorborist` **never** calls `os.RemoveAll` significantly increases user trust.

## Decision

1. **Git-only deletion:** `gorborist` deletes worktrees exclusively through `git worktree remove --force --force -- <absPath>` followed by `git worktree prune`.
2. **No `os.RemoveAll` fallback:** `gorborist` does not call `os.RemoveAll` anywhere in the codebase. If the main repository no longer exists on disk or `git worktree remove` fails, `gorborist` fails safely and surfaces a clear error message so the user can inspect and remove the directory manually if desired.
3. **Defense in depth retained:** `Cleaner` continues to enforce `ErrNotOrphaned` ([ADR-0001](0001-orphan-only-deletion.md)) and `ErrUnsafePath` containment checks (rejecting symlinks and paths outside `worktreesRoot`) before invoking Git.

## Revisit Criteria (Future Consideration)

If users frequently encounter orphaned worktrees whose main repository has already been deleted from disk, an explicit **opt-in** flag or separate confirmation prompt (e.g., `--force-rm` strictly limited to cases where `MainRepoPath` does not exist on disk and a `.git` file confirms it is a worktree) may be evaluated in a future release.

## Consequences

- **Positive:** Zero risk of `os.RemoveAll` bypassing Git or deleting unexpected directories; simpler, more auditable deletion code.
- **Trade-off:** Worktrees whose main repository was already deleted or moved from disk cannot be removed automatically by `gorborist` and must be removed manually by the user.
