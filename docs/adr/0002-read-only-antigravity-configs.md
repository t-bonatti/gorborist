# ADR-0002: Keep Antigravity Internal Configuration Files Strictly Read-Only

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

When Antigravity creates a Git worktree, references exist in three places:
1. **Filesystem:** `~/.gemini/antigravity/worktrees/<project>/<worktree>`
2. **Git metadata:** `<main-repo>/.git/worktrees/<worktree>`
3. **Antigravity project config:** the `"environments"` array inside `~/.gemini/config/projects/<project-uuid>.json`

When a worktree is deleted (manually, via `git worktree remove`, or by `gorborist`), locations (1) and (2) are cleaned up, but the stale entry remains in `~/.gemini/config/projects/<project-uuid>.json`.

This creates **"Ghost Worktrees"** in the Antigravity UI:
- Deleted worktrees continue to appear in the project's environment/worktree picker.
- Selecting a ghost entry results in a *"Workspace doesn't exist"* error.
- Over time, accumulated ghost entries can overflow the UI dropdown.

## Decision

For `v0.1.0`, `gorborist` will remain **strictly read-only** with respect to all Antigravity internal files (`conversation_summaries.db` and `config/projects/*.json`). `gorborist` will only mutate Git worktrees via `git worktree remove` / `git worktree prune`.

## Rationale

Writing to `~/.gemini/config/projects/<project-uuid>.json` carries non-trivial risks for an initial release:
1. **Concurrency / race conditions:** If Antigravity is running, it may hold the project config in memory and overwrite external edits (or require a window reload to reflect changes).
2. **Undocumented internal schema:** The JSON structure is owned by Antigravity and may change across updates without notice. Deserializing into partial structs and re-marshaling could silently drop unknown fields (such as `permissionGrants` or `settings`).

## Revisit Criteria (Future Consideration)

Ghost worktree cleanup may be revisited in a future release (e.g., `v0.2.0+`) as an explicit **opt-in** feature (such as `gorborist clean --prune-ghosts` or a dedicated command/action) if all of the following safeguards are implemented:
- Manipulate JSON generically (`map[string]any` / raw preservation) so unknown fields and formatting are never lost.
- Write atomically (write temp file + rename) and optionally create a backup before modifying any config file.
- Only remove `"environments"` entries whose target `folderUri` no longer exists on disk and has no active/archived conversation.
- Warn the user to close or reload Antigravity (`Developer: Reload Window`) when modifying project config files.

## Consequences

- **Positive:** Zero risk of corrupting Antigravity's internal state or losing user project settings (`permissionGrants`, preferences).
- **Trade-off:** Stale entries in `~/.gemini/config/projects/*.json` are not automatically cleaned when `gorborist` removes a worktree.
