package worktree

import (
	"fmt"
	"time"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/git"

	"github.com/dustin/go-humanize"
)

// Worktree represents an Antigravity git worktree on disk.
type Worktree struct {
	ProjectName string
	Name        string
	Path        string

	// Disk
	SizeBytes     int64
	SizeFormatted string

	// Git metadata
	Branch       string
	MainRepoPath string
	Commit       git.CommitInfo
	GitStatus    git.StatusInfo
	HasAltered   bool

	// Antigravity Conversation metadata
	Conversation       *antigravity.ConversationInfo
	ConversationStatus antigravity.ConversationStatus // Active, Archived, Orphaned

	// Antigravity Project metadata
	Project        *antigravity.ProjectInfo
	ProjectStatus  antigravity.ProjectStatus // Active, Inactive, Deleted, Unknown
	MainRepoExists bool

	LastActivity time.Time
	Selected     bool // For TUI multi-selection
}

// IsOrphaned returns true if there is no conversation associated with this worktree.
func (w *Worktree) IsOrphaned() bool {
	return w.ConversationStatus == antigravity.ConvStatusOrphaned
}

// IsProjectDeleted returns true if the project is no longer registered in Antigravity.
func (w *Worktree) IsProjectDeleted() bool {
	return w.ProjectStatus == antigravity.ProjectStatusDeleted || w.ProjectStatus == antigravity.ProjectStatusUnknown
}

// SummaryString returns a concise status string.
func (w *Worktree) SummaryString() string {
	alteredStr := "Clean"
	if w.HasAltered {
		alteredStr = fmt.Sprintf("%d files altered", w.GitStatus.TotalChanges)
	}

	return fmt.Sprintf(
		"[%s/%s] Branch: %s | Files: %s | Convo: %s | Project: %s | Size: %s",
		w.ProjectName,
		w.Name,
		w.Branch,
		alteredStr,
		w.ConversationStatus,
		w.ProjectStatus,
		humanize.Bytes(uint64(w.SizeBytes)),
	)
}
