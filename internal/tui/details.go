package tui

import (
	"fmt"
	"strings"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/git"
	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/charmbracelet/bubbles/viewport"
	"github.com/charmbracelet/lipgloss"
)

// detailsModel handles viewing details and git diff of a worktree.
type detailsModel struct {
	worktree *worktree.Worktree
	diffText string
	viewport viewport.Model
	width    int
	height   int
	showDiff bool
}

func newDetailsModel(wt *worktree.Worktree, width, height int) *detailsModel {
	vp := viewport.New(max(width-4, 20), max(height-8, 5))
	m := &detailsModel{
		worktree: wt,
		width:    width,
		height:   height,
		viewport: vp,
	}

	diff, err := git.GetDiff(wt.Path)
	if err != nil {
		m.diffText = "Unable to load diff: " + err.Error()
	} else {
		m.diffText = diff
	}

	m.viewport.SetContent(m.diffText)
	return m
}

func (m *detailsModel) setSize(width, height int) {
	m.width = width
	m.height = height
	m.viewport.Width = max(width-4, 20)
	m.viewport.Height = max(height-8, 5)
}

func (m *detailsModel) View() string {
	wt := m.worktree
	if wt == nil {
		return ""
	}

	boxWidth := max(m.width-6, 20)

	if m.showDiff {
		header := lipgloss.NewStyle().Bold(true).Foreground(secondaryColor).Render(
			fmt.Sprintf("Git Diff: %s/%s (%s)", wt.ProjectName, wt.Name, wt.Branch),
		)
		instructions := lipgloss.NewStyle().Foreground(mutedColor).Render(
			"[Esc/d] Back to details | [↑/↓] Scroll diff",
		)
		content := fmt.Sprintf("%s\n%s\n\n%s", header, instructions, m.viewport.View())
		return modalBoxStyle.Width(boxWidth).Render(content)
	}

	// Details View
	var b strings.Builder

	title := lipgloss.NewStyle().Bold(true).Foreground(primaryColor).Render("WORKTREE DETAILS")
	b.WriteString(title)
	b.WriteString("\n\n")

	// Info Grid
	field := func(name, value string) string {
		nameStyled := lipgloss.NewStyle().Bold(true).Foreground(mutedColor).Width(22).Render(name)
		valStyled := lipgloss.NewStyle().Foreground(fgNormal).Render(value)
		return fmt.Sprintf("%s %s\n", nameStyled, valStyled)
	}

	b.WriteString(field("Project:", wt.ProjectName))
	b.WriteString(field("Worktree:", wt.Name))
	b.WriteString(field("Branch:", wt.Branch))
	b.WriteString(field("Disk Size:", wt.SizeFormatted))
	b.WriteString(field("Worktree Path:", wt.Path))
	mainRepoStr := wt.MainRepoPath
	if wt.MainRepoExists {
		mainRepoStr += " (✓ exists on disk)"
	} else if wt.MainRepoPath != "" {
		mainRepoStr += " (✖ directory not found on disk!)"
	}
	b.WriteString(field("Main Repository:", mainRepoStr))

	// Commit info
	if wt.Commit.Hash != "" {
		commitStr := fmt.Sprintf("%s - %s (%s)", wt.Commit.Hash, wt.Commit.Subject, wt.Commit.RelativeTime)
		b.WriteString(field("Latest Commit:", commitStr))
	}

	b.WriteString("\n")

	// Git Status / Altered Files
	if wt.HasAltered {
		dirtyNotice := lipgloss.NewStyle().Bold(true).Foreground(dirtyColor).Render(
			fmt.Sprintf("⚠ ALTERED FILES (%d uncommitted changes):", wt.GitStatus.TotalChanges),
		)
		b.WriteString(dirtyNotice)
		b.WriteByte('\n')
		for i, ch := range wt.GitStatus.Changes {
			if i >= 10 {
				fmt.Fprintf(&b, "   ... and %d more files\n", len(wt.GitStatus.Changes)-10)
				break
			}
			fmt.Fprintf(&b, "   [%s] %s\n", ch.Status, ch.Path)
		}
		b.WriteByte('\n')
		b.WriteString(lipgloss.NewStyle().Foreground(accentColor).Render("Press [d] to view 'git diff'"))
		b.WriteByte('\n')
	} else {
		b.WriteString(lipgloss.NewStyle().Foreground(cleanColor).Render("✓ Clean working tree (no uncommitted changes)"))
		b.WriteByte('\n')
	}

	b.WriteByte('\n')

	// Antigravity Info
	convoTitle := lipgloss.NewStyle().Bold(true).Foreground(secondaryColor).Render("ANTIGRAVITY STATUS:")
	b.WriteString(convoTitle)
	b.WriteByte('\n')

	switch wt.ConversationStatus {
	case antigravity.ConvStatusActive:
		b.WriteString(field("Conversation:", "🟢 Active (exists in Antigravity)"))
	case antigravity.ConvStatusArchived:
		b.WriteString(field("Conversation:", "📦 Archived (archived in Antigravity history)"))
	default:
		b.WriteString(field("Conversation:", "🔴 Orphan (conversation was deleted from Antigravity!)"))
	}

	if wt.Conversation != nil {
		if wt.Conversation.Title != "" {
			b.WriteString(field("Conversation Title:", wt.Conversation.Title))
		}
		b.WriteString(field("Conversation ID:", wt.Conversation.ID))
	}

	switch wt.ProjectStatus {
	case antigravity.ProjectStatusActive:
		b.WriteString(field("Antigravity Project:", "🟢 Active (project currently open in Antigravity)"))
	case antigravity.ProjectStatusInactive:
		b.WriteString(field("Antigravity Project:", "⚪ Inactive (registered in Antigravity)"))
	default:
		b.WriteString(field("Antigravity Project:", "🔴 Deleted (project configuration was removed from Antigravity)"))
	}

	b.WriteByte('\n')
	footerText := fmt.Sprintf(
		"[Esc/Enter] Back to list | [d] View Diff | 🔒 Protected: Conversation is %s in Antigravity",
		wt.ConversationStatus,
	)
	if wt.IsOrphaned() {
		footerText = "[Esc/Enter] Back to list | [d] View Diff | [x] Delete this worktree"
	}
	b.WriteString(lipgloss.NewStyle().Foreground(mutedColor).Render(footerText))

	return modalBoxStyle.Width(boxWidth).Render(b.String())
}
