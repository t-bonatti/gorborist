package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/charmbracelet/lipgloss"
)

// confirmType represents the kind of confirmation modal being shown.
type confirmType int

const (
	confirmDeleteSingle confirmType = iota
	confirmDeleteSelected
	confirmCleanOrphans
)

// confirmModel manages the confirmation modal.
type confirmModel struct {
	kind           confirmType
	targetWorktree *worktree.Worktree
	selectedCount  int
	reclaimable    string
	width          int
	height         int
}

func newConfirmSingle(wt *worktree.Worktree, width, height int) *confirmModel {
	return &confirmModel{
		kind:           confirmDeleteSingle,
		targetWorktree: wt,
		width:          width,
		height:         height,
	}
}

func newConfirmSelected(count int, reclaimable string, width, height int) *confirmModel {
	return &confirmModel{
		kind:          confirmDeleteSelected,
		selectedCount: count,
		reclaimable:   reclaimable,
		width:         width,
		height:        height,
	}
}

func newConfirmCleanOrphans(count int, reclaimable string, width, height int) *confirmModel {
	return &confirmModel{
		kind:          confirmCleanOrphans,
		selectedCount: count,
		reclaimable:   reclaimable,
		width:         width,
		height:        height,
	}
}

func (m *confirmModel) View() string {
	var b strings.Builder

	switch m.kind {
	case confirmDeleteSingle:
		wt := m.targetWorktree
		title := lipgloss.NewStyle().Bold(true).Foreground(orphanColor).Render("CONFIRM WORKTREE DELETION")
		b.WriteString(title)
		b.WriteString("\n\n")

		fmt.Fprintf(&b, "Are you sure you want to delete worktree: %s/%s?\n\n",
			lipgloss.NewStyle().Bold(true).Foreground(fgNormal).Render(wt.ProjectName),
			lipgloss.NewStyle().Bold(true).Foreground(accentColor).Render(wt.Name),
		)

		fmt.Fprintf(&b, "Path: %s\nSpace to reclaim: %s\n\n",
			lipgloss.NewStyle().Foreground(mutedColor).Render(wt.Path),
			lipgloss.NewStyle().Bold(true).Foreground(cleanColor).Render(wt.SizeFormatted),
		)

		if wt.HasAltered {
			warnMsg := fmt.Sprintf(
				"⚠ WARNING: This worktree has %d uncommitted changes!\nDeleting it will permanently discard these changes.",
				wt.GitStatus.TotalChanges,
			)
			warn := lipgloss.NewStyle().Bold(true).Foreground(dirtyColor).Render(warnMsg)
			b.WriteString(warn)
			b.WriteString("\n\n")
		}

	case confirmDeleteSelected:
		title := lipgloss.NewStyle().Bold(true).Foreground(orphanColor).Render("CONFIRM BULK DELETION")
		b.WriteString(title)
		b.WriteString("\n\n")

		countStr := lipgloss.NewStyle().Bold(true).Foreground(accentColor).Render(strconv.Itoa(m.selectedCount))
		fmt.Fprintf(&b, "Are you sure you want to delete the %s selected worktrees?\n\n", countStr)

		fmt.Fprintf(&b, "Total space to be reclaimed: %s\n\n",
			lipgloss.NewStyle().Bold(true).Foreground(cleanColor).Render(m.reclaimable),
		)

	case confirmCleanOrphans:
		title := lipgloss.NewStyle().Bold(true).Foreground(secondaryColor).Render("AUTOMATIC ORPHAN CLEANUP")
		b.WriteString(title)
		b.WriteString("\n\n")

		countStr := lipgloss.NewStyle().Bold(true).Foreground(accentColor).Render(strconv.Itoa(m.selectedCount))
		fmt.Fprintf(
			&b,
			"Found %s clean orphaned worktrees.\n(Conversations have already been deleted from Antigravity)\n\n",
			countStr,
		)

		fmt.Fprintf(&b, "Disk space to be reclaimed: %s\n\n",
			lipgloss.NewStyle().Bold(true).Foreground(cleanColor).Render(m.reclaimable),
		)

		b.WriteString(lipgloss.NewStyle().Foreground(mutedColor).Render(
			"Note: Worktrees with uncommitted changes will be skipped to protect your data.",
		))
		b.WriteString("\n\n")
	}

	confirmBtn := lipgloss.NewStyle().
		Bold(true).
		Foreground(lipgloss.Color("#FFFFFF")).
		Background(orphanColor).
		Padding(0, 2).
		Render("[y] Yes, Confirm")
	cancelBtn := lipgloss.NewStyle().
		Bold(true).
		Foreground(fgNormal).
		Background(bgDark).
		Padding(0, 2).
		Render("[n/Esc] Cancel")
	fmt.Fprintf(&b, "%s  %s", confirmBtn, cancelBtn)

	boxWidth := max(min(m.width-10, 75), 30)
	return warningBoxStyle.Width(boxWidth).Render(b.String())
}
