# 🌳 gorborist

[![CI](https://github.com/t-bonatti/gorborist/actions/workflows/ci.yml/badge.svg)](https://github.com/t-bonatti/gorborist/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/Go-1.27+-00ADD8?logo=go&logoColor=white)](go.mod)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)

> **Antigravity Git Worktree Manager in Go with TUI (Terminal User Interface)**

**gorborist** is a cross-platform CLI and interactive TUI utility designed to resolve disk clutter and orphan worktrees left behind by **Google Antigravity** when conversations are deleted.

![gorborist TUI screenshot](docs/assets/screenshot.png)

---

## 🎯 The Problem

When Antigravity runs tasks in isolated workspaces, it generates **git worktrees** (typically located under `~/.gemini/antigravity/worktrees/<project>/<worktree>`).

However, when you delete a conversation in Antigravity, the associated worktree and all its files (often including heavy directories such as `node_modules`, build artifacts, and vendor caches) **remain on disk**. Over time, this accumulates tens of gigabytes of wasted storage.

**gorborist** solves this by:
1. Discovering and listing all worktrees created by Antigravity across all projects.
2. Detecting **uncommitted changes (`dirty`)** to prevent accidental data loss.
3. Filtering out active conversations automatically and showing only **archived** or **orphaned** worktrees (whose conversation was deleted from Antigravity).
4. Highlighting worktrees whose **Antigravity project was deleted** (`✖`).
5. Providing an interactive TUI to inspect details, view **Git Diff**, and **safely remove** individual or batch orphaned worktrees.

---

## ✨ Features

- **Complete Worktree Discovery**: Lists all worktrees grouped by project, displaying git branch, latest commit, disk usage, and status.
- **Uncommitted Changes Detection (`dirty`)**: Warns if a worktree has uncommitted, modified, or untracked files.
- **Antigravity Conversation Status**:
  - Active conversations are automatically excluded since they cannot be altered.
  - 📦 **Archived**: Conversation is archived in Antigravity (visible for inspection, protected from deletion).
  - 🔴 **Orphan**: Conversation was deleted from Antigravity, but the worktree remains on disk (eligible for cleanup).
- **Deleted Project Detection**:
  - Projects removed from `~/.gemini/config/projects/` are highlighted with `✖` in the `PROJECT` column.
- **Interactive TUI (Bubble Tea + Lipgloss)**:
  - Responsive terminal layout with pixel-perfect column alignment.
  - Filter tabs: `[1] Orphaned` (default), `[2] Archived`, `[3] All`.
  - Real-time search (`/`) across worktree name, project, or branch.
  - High-visibility selection highlight and cursor pointer (`▶ `).
  - Built-in **Git Diff** viewer (`[d]`) inside details view.
  - Safe confirmation modals with warnings before deleting dirty worktrees, plus a live asynchronous progress modal for large repositories.
  - Quick open in default file manager / Finder (`[o]`).
- **Non-Interactive CLI Commands**:
  - `gorborist list`: table output or `--json` output for CI and shell scripting.
  - `gorborist clean`: batch cleanup of orphaned worktrees with `--dry-run` simulation mode.

---

## 🚀 Installation & Building

### Prerequisites
- **Go 1.27+**
- **Git**

### Install with `go install`
```bash
go install github.com/t-bonatti/gorborist@latest
```

### Build from source
```bash
git clone https://github.com/t-bonatti/gorborist.git
cd gorborist
go build -o gorborist .
```

---

## 🖥️ Usage

### 1. Interactive Mode (TUI)
Launch the interactive terminal user interface:
```bash
gorborist
```

#### ⌨️ Keyboard Shortcuts:
| Key | Action |
|---|---|
| `↑` / `k`, `↓` / `j` | Navigate rows |
| `PageUp` / `PageDown` | Scroll 10 items up / down |
| `Home` / `End` | Jump to top / bottom |
| `Tab` / `Shift+Tab` | Cycle through filter tabs |
| `1` through `3` | Switch directly to tab (Orphaned, Archived, All) |
| `/` | Activate real-time search filter |
| `Esc` | Clear search or dismiss detail/confirmation modal |
| `Space` | Toggle selection checkbox on current row |
| `a` | Select or deselect all visible worktrees |
| `Enter` or `v` | Open **Details** view for selected worktree |
| `d` (in list) | Confirm and **delete** selected worktree |
| `d` (in details) | Toggle **Git Diff** viewer |
| `x` | Confirm and delete all selected worktrees |
| `c` | **Clean Orphans**: batch delete all clean orphaned worktrees |
| `o` | Open worktree directory in Finder / file manager |
| `r` | Refresh disk scan and reload status |
| `q` or `Ctrl+C` | Quit |

---

### 2. CLI Mode (Non-interactive)

#### List worktrees:
```bash
# Standard table output
gorborist list

# Fast listing (skips recursive disk size calculation)
gorborist list --fast

# Filter only orphaned worktrees
gorborist list --orphans

# Filter only worktrees with uncommitted changes
gorborist list --dirty

# Filter by project
gorborist list --project my-app

# JSON output (ideal for automation and scripts)
gorborist list --json
```

#### Clean orphaned worktrees:
```bash
# Dry run simulation (safe test mode)
gorborist clean --dry-run

# Interactive cleanup with confirmation prompt
gorborist clean

# Force cleanup without confirmation prompt
gorborist clean --force

# Clean only worktrees for a specific project
gorborist clean --project my-app
```

---

## 🛡️ Data Safety

- **Orphan-Only Deletion**: Only worktrees whose conversation was deleted from Antigravity (`Orphaned`) can be removed. Active and archived conversations are strictly protected ([ADR-0001](docs/adr/0001-orphan-only-deletion.md)).
- **Read-Only on Antigravity Configs**: `gorborist` never modifies Antigravity's internal SQLite database or project JSON files ([ADR-0002](docs/adr/0002-read-only-antigravity-configs.md)).
- **Dirty Worktree Protection**: By default, `gorborist` skips worktrees containing uncommitted changes (`dirty`) during automatic cleanups, and displays an explicit warning before manual deletion.
- **Git-Only Deletion (No `rm -rf`)**: Removals are delegated exclusively to `git worktree remove` followed by `git worktree prune` — `gorborist` never runs `os.RemoveAll` behind Git's back ([ADR-0003](docs/adr/0003-git-only-worktree-deletion.md)).

---

## 📁 Project Structure

```
gorborist/
├── main.go                     # Application entrypoint
├── .github/workflows/ci.yml    # Cross-platform CI (test -race, lint, govulncheck)
├── .golangci.yml               # golangci-lint v2 configuration
├── docs/
│   ├── adr/                    # Architecture Decision Records
│   └── assets/                 # Documentation screenshots
├── cmd/
│   ├── root.go                 # Root Cobra command & TUI launcher
│   ├── list.go                 # `gorborist list` CLI subcommand
│   └── clean.go                # `gorborist clean` CLI subcommand
├── internal/
│   ├── antigravity/            # SQLite reader, project config loader & tests
│   ├── git/                    # Git porcelain status, diff, worktree remove/prune & tests
│   ├── worktree/               # Domain model, concurrent scanner, safe cleaner & tests
│   └── tui/                    # Bubble Tea Elm model, details/diff, modals, styles & tests
├── CONTRIBUTING.md
├── SECURITY.md
├── LICENSE
└── go.mod / go.sum
```

---

## 📄 License

Licensed under the [MIT License](LICENSE).
