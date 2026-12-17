# ADR-0001: Restrict Worktree Deletion Strictly to Orphaned Conversations

- **Status:** Accepted
- **Date:** 2026-12-14

## Context

Google Antigravity stores conversation metadata in `~/.gemini/antigravity/conversation_summaries.db` and creates Git worktrees under `~/.gemini/antigravity/worktrees/<project>/<worktree>`.

A worktree on disk falls into one of three conversation states:
1. **Active**: The conversation exists in Antigravity and is not archived (whether currently running or waiting in history).
2. **Archived**: The conversation still exists in Antigravity history (`archived = 1`) and can be unarchived/resumed by the user at any time.
3. **Orphaned**: The conversation was permanently deleted from Antigravity, leaving only the worktree directory on disk.

Deleting a worktree tied to an Active or Archived conversation can corrupt an in-progress session or break workspace references if the user later unarchives and resumes the conversation.

## Decision

1. **Orphan-only deletion:** `gorborist` strictly permits deleting worktrees with status `Orphaned`. This rule is enforced across all layers — domain (`Cleaner.DeleteWorktree`), TUI selection/actions, and CLI (`gorborist clean`).
2. **Exclude Active worktrees from listings:** Because active conversations cannot be altered, `Scanner.ScanMetadata` skips them entirely (after matching against `conversation_summaries.db` so they are never misclassified as orphaned).
3. **Read-only visibility for Archived worktrees:** Archived worktrees remain inspectable (e.g., via the `[2] Archived` and `[3] All` TUI tabs) for disk-usage visibility, but are visually marked as protected and cannot be selected or deleted.
4. **Default TUI filter:** The TUI opens directly on `[1] Orphaned` so users immediately see actionable cleanup candidates.

## Consequences

- **Positive:** Eliminates the risk of accidentally breaking active or unarchived Antigravity sessions, and speeds up scanning by skipping Git/size inspection on active worktrees.
- **Trade-off:** Users who want to reclaim disk space from an archived conversation must first delete that conversation in Antigravity so it becomes `Orphaned`.
