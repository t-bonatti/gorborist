package tui

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/charmbracelet/bubbles/spinner"
	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/dustin/go-humanize"
)

// viewMode defines which screen or modal is active.
type viewMode int

const (
	modeList viewMode = iota
	modeDetails
	modeConfirm
	modeDeleting
)

// tabType represents active filter tab.
type tabType int

const (
	tabOrphaned tabType = iota
	tabArchived
	tabAll
)

// Messages
type worktreesLoadedMsg struct {
	items []*worktree.Worktree
	err   error
}

type sizeComputedMsg struct {
	path      string
	size      int64
	formatted string
}

type statusClearMsg struct{}

type deleteOneDoneMsg struct {
	wt  *worktree.Worktree
	err error
}

// appModel is the top-level Bubble Tea model.
type appModel struct {
	scanner   *worktree.Scanner
	cleaner   *worktree.Cleaner
	worktrees []*worktree.Worktree

	// View state
	viewMode   viewMode
	activeTab  tabType
	cursor     int
	scrollOff  int
	width      int
	height     int
	isLoading  bool
	spinner    spinner.Model
	statusMsg  string
	isErrorMsg bool

	// Search filter
	searchFocused bool
	searchInput   textinput.Model

	// Sub-models
	detailsModel *detailsModel
	confirmModel *confirmModel

	// Async deletion progress state
	deleteQueue     []*worktree.Worktree
	deleteCurrent   *worktree.Worktree
	deleteTotal     int
	deleteDone      int
	deleteDeleted   int
	deleteFreed     int64
	deleteErrors    []string
	deleteStartedAt time.Time
}

func newAppModel(scanner *worktree.Scanner, cleaner *worktree.Cleaner) *appModel {
	sp := spinner.New()
	sp.Spinner = spinner.Dot
	sp.Style = lipgloss.NewStyle().Foreground(secondaryColor)

	ti := textinput.New()
	ti.Placeholder = "type to filter by name, branch, project..."
	ti.CharLimit = 100
	ti.Width = 40

	return &appModel{
		scanner:     scanner,
		cleaner:     cleaner,
		isLoading:   true,
		spinner:     sp,
		searchInput: ti,
		activeTab:   tabOrphaned,
	}
}

// Run starts the Bubble Tea TUI.
func Run(scanner *worktree.Scanner, cleaner *worktree.Cleaner) error {
	p := tea.NewProgram(newAppModel(scanner, cleaner), tea.WithAltScreen())
	_, err := p.Run()
	return err
}

func (m *appModel) Init() tea.Cmd {
	return tea.Batch(
		m.spinner.Tick,
		m.loadWorktreesCmd(),
	)
}

func (m *appModel) loadWorktreesCmd() tea.Cmd {
	return func() tea.Msg {
		items, err := m.scanner.ScanMetadata()
		return worktreesLoadedMsg{items: items, err: err}
	}
}

func (m *appModel) calculateSizeCmd(path string) tea.Cmd {
	return func() tea.Msg {
		size, formatted := m.scanner.ComputeSize(path)
		return sizeComputedMsg{
			path:      path,
			size:      size,
			formatted: formatted,
		}
	}
}

func (m *appModel) clearStatusCmd() tea.Cmd {
	return tea.Tick(4*time.Second, func(time.Time) tea.Msg {
		return statusClearMsg{}
	})
}

func (m *appModel) deleteNextCmd(wt *worktree.Worktree) tea.Cmd {
	return func() tea.Msg {
		err := m.cleaner.DeleteWorktree(wt, true)
		return deleteOneDoneMsg{wt: wt, err: err}
	}
}

func (m *appModel) startDeleting(targets []*worktree.Worktree) tea.Cmd {
	if len(targets) == 0 {
		m.viewMode = modeList
		return nil
	}

	m.viewMode = modeDeleting
	m.deleteTotal = len(targets)
	m.deleteDone = 0
	m.deleteDeleted = 0
	m.deleteFreed = 0
	m.deleteErrors = []string{}
	m.deleteStartedAt = time.Now()
	m.deleteCurrent = targets[0]
	m.deleteQueue = targets[1:]

	return tea.Batch(
		m.spinner.Tick,
		m.deleteNextCmd(m.deleteCurrent),
	)
}

func (m *appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	cmds := []tea.Cmd{}

	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		if m.detailsModel != nil {
			m.detailsModel.setSize(msg.Width, msg.Height)
		}
		if m.confirmModel != nil {
			m.confirmModel.width = msg.Width
			m.confirmModel.height = msg.Height
		}

	case spinner.TickMsg:
		if m.isLoading || m.viewMode == modeDeleting {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			cmds = append(cmds, cmd)
		}

	case deleteOneDoneMsg:
		m.deleteDone++
		if msg.err != nil {
			m.deleteErrors = append(m.deleteErrors, fmt.Sprintf("%s/%s: %v", msg.wt.ProjectName, msg.wt.Name, msg.err))
		} else {
			m.deleteDeleted++
			if msg.wt.SizeBytes > 0 {
				m.deleteFreed += msg.wt.SizeBytes
			}
			// Remove from current list immediately
			updated := make([]*worktree.Worktree, 0, len(m.worktrees))
			for _, wt := range m.worktrees {
				if wt.Path != msg.wt.Path {
					updated = append(updated, wt)
				}
			}
			m.worktrees = updated
		}

		if len(m.deleteQueue) > 0 {
			m.deleteCurrent = m.deleteQueue[0]
			m.deleteQueue = m.deleteQueue[1:]
			cmds = append(cmds, m.deleteNextCmd(m.deleteCurrent))
			break
		}

		m.viewMode = modeList
		m.deleteCurrent = nil
		m.clampCursor()

		freedStr := humanize.Bytes(uint64(m.deleteFreed))
		switch {
		case m.deleteTotal == 1 && len(m.deleteErrors) > 0:
			m.statusMsg = fmt.Sprintf("Error deleting: %s", m.deleteErrors[0])
			m.isErrorMsg = true
		case m.deleteTotal == 1:
			m.statusMsg = fmt.Sprintf("Worktree %q deleted! Freed %s.", msg.wt.Name, freedStr)
			m.isErrorMsg = false
		case len(m.deleteErrors) > 0:
			m.statusMsg = fmt.Sprintf(
				"Deletion finished with warnings: %d/%d deleted (%s freed). %d errors.",
				m.deleteDeleted,
				m.deleteTotal,
				freedStr,
				len(m.deleteErrors),
			)
			m.isErrorMsg = true
		default:
			m.statusMsg = fmt.Sprintf("Deleted %d worktrees. Freed %s!", m.deleteDeleted, freedStr)
			m.isErrorMsg = false
		}

		m.isLoading = true
		cmds = append(cmds, m.spinner.Tick, m.loadWorktreesCmd(), m.clearStatusCmd())

	case worktreesLoadedMsg:
		m.isLoading = false
		if msg.err != nil {
			m.statusMsg = "Error scanning worktrees: " + msg.err.Error()
			m.isErrorMsg = true
			break
		}

		m.worktrees = msg.items
		m.clampCursor()

		// Launch background size calculations
		for _, wt := range m.worktrees {
			cmds = append(cmds, m.calculateSizeCmd(wt.Path))
		}

	case sizeComputedMsg:
		for _, wt := range m.worktrees {
			if wt.Path == msg.path {
				wt.SizeBytes = msg.size
				wt.SizeFormatted = msg.formatted
				break
			}
		}

	case statusClearMsg:
		m.statusMsg = ""
		m.isErrorMsg = false

	case tea.KeyMsg:
		// Search input mode
		if m.searchFocused {
			switch msg.String() {
			case "enter", "esc":
				m.searchFocused = false
				m.searchInput.Blur()
				return m, nil
			default:
				var cmd tea.Cmd
				m.searchInput, cmd = m.searchInput.Update(msg)
				m.clampCursor()
				return m, cmd
			}
		}

		// Modal modes
		switch m.viewMode {
		case modeDeleting:
			if msg.String() == "ctrl+c" {
				return m, tea.Quit
			}
			return m, nil
		case modeDetails:
			return m.updateDetails(msg)
		case modeConfirm:
			return m.updateConfirm(msg)
		}

		// Normal List Mode
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit

		case "up", "k":
			if m.cursor > 0 {
				m.cursor--
			}

		case "down", "j":
			filtered := m.getFilteredWorktrees()
			if m.cursor < len(filtered)-1 {
				m.cursor++
			}

		case "pgup":
			m.cursor = max(m.cursor-10, 0)

		case "pgdown":
			filtered := m.getFilteredWorktrees()
			if len(filtered) > 0 {
				m.cursor = min(m.cursor+10, len(filtered)-1)
			}

		case "home", "g":
			m.cursor = 0

		case "end", "G":
			filtered := m.getFilteredWorktrees()
			if len(filtered) > 0 {
				m.cursor = len(filtered) - 1
			}

		case "tab":
			m.activeTab = (m.activeTab + 1) % 3
			m.cursor = 0
			m.scrollOff = 0

		case "shift+tab":
			m.activeTab = (m.activeTab + 2) % 3
			m.cursor = 0
			m.scrollOff = 0

		case "1":
			m.activeTab = tabOrphaned
			m.cursor = 0
			m.scrollOff = 0
		case "2":
			m.activeTab = tabArchived
			m.cursor = 0
			m.scrollOff = 0
		case "3":
			m.activeTab = tabAll
			m.cursor = 0
			m.scrollOff = 0

		case "/":
			m.searchFocused = true
			m.searchInput.Focus()
			return m, textinput.Blink

		case "esc":
			if m.searchInput.Value() != "" {
				m.searchInput.SetValue("")
				m.clampCursor()
			}

		case " ":
			filtered := m.getFilteredWorktrees()
			if m.cursor < 0 || m.cursor >= len(filtered) {
				break
			}
			target := filtered[m.cursor]
			if !target.IsOrphaned() {
				m.statusMsg = fmt.Sprintf(
					"Cannot select %q: only orphaned worktrees can be selected for deletion",
					target.Name,
				)
				m.isErrorMsg = true
				cmds = append(cmds, m.clearStatusCmd())
				break
			}
			target.Selected = !target.Selected

		case "a":
			filtered := m.getFilteredWorktrees()
			hasSelectable := false
			allSelected := true
			for _, wt := range filtered {
				if !wt.IsOrphaned() {
					continue
				}
				hasSelectable = true
				if !wt.Selected {
					allSelected = false
					break
				}
			}
			if !hasSelectable {
				m.statusMsg = "No orphaned worktrees available to select in current view."
				m.isErrorMsg = true
				cmds = append(cmds, m.clearStatusCmd())
				break
			}
			for _, wt := range filtered {
				if wt.IsOrphaned() {
					wt.Selected = !allSelected
				}
			}

		case "enter", "v":
			filtered := m.getFilteredWorktrees()
			if m.cursor >= 0 && m.cursor < len(filtered) {
				m.detailsModel = newDetailsModel(filtered[m.cursor], m.width, m.height)
				m.viewMode = modeDetails
			}

		case "d":
			// Single delete
			filtered := m.getFilteredWorktrees()
			if m.cursor < 0 || m.cursor >= len(filtered) {
				break
			}
			target := filtered[m.cursor]
			if !target.IsOrphaned() {
				m.statusMsg = fmt.Sprintf(
					"Cannot delete %q: conversation is %s in Antigravity (only orphaned worktrees can be deleted)",
					target.Name,
					target.ConversationStatus,
				)
				m.isErrorMsg = true
				cmds = append(cmds, m.clearStatusCmd())
				break
			}
			m.confirmModel = newConfirmSingle(target, m.width, m.height)
			m.viewMode = modeConfirm

		case "x":
			// Delete selected
			selected := m.getSelectedWorktrees()
			validSelected := make([]*worktree.Worktree, 0, len(selected))
			var totalBytes int64
			for _, wt := range selected {
				if !wt.IsOrphaned() {
					wt.Selected = false
					continue
				}
				validSelected = append(validSelected, wt)
				if wt.SizeBytes > 0 {
					totalBytes += wt.SizeBytes
				}
			}
			if len(validSelected) == 0 {
				m.statusMsg = "No orphaned worktree selected. Use [Space] to select or [d] on current line."
				m.isErrorMsg = true
				cmds = append(cmds, m.clearStatusCmd())
				break
			}
			m.confirmModel = newConfirmSelected(
				len(validSelected),
				humanize.Bytes(uint64(totalBytes)),
				m.width,
				m.height,
			)
			m.viewMode = modeConfirm

		case "c":
			// Clean all orphaned & clean worktrees
			var count int
			var totalBytes int64
			for _, wt := range m.worktrees {
				if wt.IsOrphaned() && !wt.HasAltered {
					count++
					if wt.SizeBytes > 0 {
						totalBytes += wt.SizeBytes
					}
				}
			}
			if count == 0 {
				m.statusMsg = "No clean orphaned worktrees to delete."
				cmds = append(cmds, m.clearStatusCmd())
				break
			}
			m.confirmModel = newConfirmCleanOrphans(
				count,
				humanize.Bytes(uint64(totalBytes)),
				m.width,
				m.height,
			)
			m.viewMode = modeConfirm

		case "o":
			filtered := m.getFilteredWorktrees()
			if m.cursor >= 0 && m.cursor < len(filtered) {
				wt := filtered[m.cursor]
				if err := openFolder(wt.Path); err != nil {
					m.statusMsg = fmt.Sprintf("Failed to open folder %q: %v", wt.Name, err)
					m.isErrorMsg = true
				} else {
					m.statusMsg = fmt.Sprintf("Folder opened: %s", wt.Name)
					m.isErrorMsg = false
				}
				cmds = append(cmds, m.clearStatusCmd())
			}

		case "r":
			m.isLoading = true
			m.statusMsg = "Refreshing worktrees..."
			cmds = append(cmds, m.spinner.Tick, m.loadWorktreesCmd(), m.clearStatusCmd())
		}
	}

	return m, tea.Batch(cmds...)
}

func (m *appModel) updateDetails(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "esc", "enter":
		if m.detailsModel.showDiff {
			m.detailsModel.showDiff = false
		} else {
			m.viewMode = modeList
			m.detailsModel = nil
		}
	case "d":
		m.detailsModel.showDiff = !m.detailsModel.showDiff
	case "x":
		wt := m.detailsModel.worktree
		if !wt.IsOrphaned() {
			m.statusMsg = fmt.Sprintf(
				"Cannot delete %q: conversation is %s in Antigravity (only orphaned worktrees can be deleted)",
				wt.Name,
				wt.ConversationStatus,
			)
			m.isErrorMsg = true
			return m, m.clearStatusCmd()
		}
		m.viewMode = modeConfirm
		m.confirmModel = newConfirmSingle(wt, m.width, m.height)
	case "up", "k":
		m.detailsModel.viewport.ScrollUp(1)
	case "down", "j":
		m.detailsModel.viewport.ScrollDown(1)
	case "pgup":
		m.detailsModel.viewport.HalfPageUp()
	case "pgdown":
		m.detailsModel.viewport.HalfPageDown()
	}
	return m, nil
}

func (m *appModel) updateConfirm(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch strings.ToLower(msg.String()) {
	case "n", "esc":
		m.viewMode = modeList
		m.confirmModel = nil
		return m, nil

	case "y", "enter":
		cm := m.confirmModel
		m.confirmModel = nil

		targets := []*worktree.Worktree{}
		switch cm.kind {
		case confirmDeleteSingle:
			if cm.targetWorktree != nil {
				targets = []*worktree.Worktree{cm.targetWorktree}
			}

		case confirmDeleteSelected:
			for _, wt := range m.getSelectedWorktrees() {
				if wt.IsOrphaned() {
					targets = append(targets, wt)
				}
			}

		case confirmCleanOrphans:
			for _, wt := range m.worktrees {
				if wt.IsOrphaned() && !wt.HasAltered {
					targets = append(targets, wt)
				}
			}
		}

		if len(targets) == 0 {
			m.viewMode = modeList
			m.statusMsg = "No orphaned worktrees eligible for deletion."
			m.isErrorMsg = true
			return m, m.clearStatusCmd()
		}

		return m, m.startDeleting(targets)
	}

	return m, nil
}

func (m *appModel) View() string {
	if m.width == 0 {
		return "Loading..."
	}

	var b strings.Builder

	// Top Banner
	b.WriteString(m.renderHeader())
	b.WriteByte('\n')

	// Stats Badges
	b.WriteString(m.renderStats())
	b.WriteString("\n\n")

	// Filter Tabs & Search
	b.WriteString(m.renderTabsAndSearch())
	b.WriteString("\n\n")

	// Content based on view mode
	switch m.viewMode {
	case modeDeleting:
		b.WriteString(m.renderDeleting())
		b.WriteByte('\n')
	case modeDetails:
		if m.detailsModel != nil {
			b.WriteString(m.detailsModel.View())
			b.WriteByte('\n')
		}
	case modeConfirm:
		if m.confirmModel != nil {
			b.WriteString(m.confirmModel.View())
			b.WriteByte('\n')
		}
	default:
		if m.isLoading && len(m.worktrees) == 0 {
			fmt.Fprintf(&b, "\n   %s Scanning worktrees and checking status...\n\n", m.spinner.View())
		} else {
			b.WriteString(m.renderTable())
			b.WriteByte('\n')
		}
	}

	// Footer / Status Bar
	b.WriteString(m.renderFooter())

	return b.String()
}

func (m *appModel) renderDeleting() string {
	var b strings.Builder

	heading := "DELETING WORKTREE..."
	if m.deleteTotal > 1 {
		heading = "DELETING WORKTREES..."
	}
	title := lipgloss.NewStyle().Bold(true).Foreground(secondaryColor).Render(heading)
	b.WriteString(title)
	b.WriteString("\n\n")

	if m.deleteCurrent != nil {
		wt := m.deleteCurrent
		sizePart := ""
		if wt.SizeFormatted != "" && wt.SizeFormatted != "..." {
			sizePart = fmt.Sprintf(" (%s)", wt.SizeFormatted)
		}

		if m.deleteTotal > 1 {
			fmt.Fprintf(&b, "%s Removing %d of %d: %s/%s%s\n\n",
				m.spinner.View(),
				m.deleteDone+1,
				m.deleteTotal,
				lipgloss.NewStyle().Bold(true).Foreground(fgNormal).Render(wt.ProjectName),
				lipgloss.NewStyle().Bold(true).Foreground(accentColor).Render(wt.Name),
				lipgloss.NewStyle().Foreground(cleanColor).Render(sizePart),
			)
		} else {
			fmt.Fprintf(&b, "%s Removing %s/%s%s\n\n",
				m.spinner.View(),
				lipgloss.NewStyle().Bold(true).Foreground(fgNormal).Render(wt.ProjectName),
				lipgloss.NewStyle().Bold(true).Foreground(accentColor).Render(wt.Name),
				lipgloss.NewStyle().Foreground(cleanColor).Render(sizePart),
			)
		}

		fmt.Fprintf(&b, "Path: %s\n", lipgloss.NewStyle().Foreground(mutedColor).Render(wt.Path))
	} else {
		fmt.Fprintf(&b, "%s Finishing cleanup...\n", m.spinner.View())
	}

	if m.deleteTotal > 1 {
		barWidth := 30
		filled := min((m.deleteDone*barWidth)/m.deleteTotal, barWidth)
		bar := lipgloss.NewStyle().Foreground(secondaryColor).Render(strings.Repeat("█", filled)) +
			lipgloss.NewStyle().Foreground(mutedColor).Render(strings.Repeat("░", barWidth-filled))
		pct := (m.deleteDone * 100) / m.deleteTotal
		fmt.Fprintf(&b, "\nProgress: [%s] %d/%d (%d%%)\n", bar, m.deleteDone, m.deleteTotal, pct)
	}

	elapsed := time.Since(m.deleteStartedAt).Round(time.Second)
	var meta []string
	meta = append(meta, fmt.Sprintf("Elapsed: %s", elapsed))
	if m.deleteFreed > 0 {
		meta = append(meta, fmt.Sprintf("Freed so far: %s", humanize.Bytes(uint64(m.deleteFreed))))
	}
	if len(m.deleteErrors) > 0 {
		errBadge := lipgloss.NewStyle().
			Foreground(orphanColor).
			Render(fmt.Sprintf("Errors: %d", len(m.deleteErrors)))
		meta = append(meta, errBadge)
	}
	b.WriteByte('\n')
	b.WriteString(lipgloss.NewStyle().Foreground(fgNormal).Render(strings.Join(meta, "  •  ")))
	b.WriteString("\n\n")

	b.WriteString(lipgloss.NewStyle().Foreground(mutedColor).Render(
		"Please wait — large repositories may take a while to remove.",
	))

	boxWidth := max(min(m.width-10, 78), 40)
	return modalBoxStyle.Width(boxWidth).Render(b.String())
}

func (m *appModel) renderHeader() string {
	title := titleStyle.Render(" GORBORIST ")
	subtitle := subtitleStyle.Render("Antigravity Git Worktree Manager")
	return fmt.Sprintf("%s %s", title, subtitle)
}

func (m *appModel) renderStats() string {
	var total, orphans, archived, dirty, deletedProjCount int
	var totalBytes, orphanBytes int64

	for _, wt := range m.worktrees {
		total++
		if wt.SizeBytes > 0 {
			totalBytes += wt.SizeBytes
		}
		if wt.IsOrphaned() {
			orphans++
			if wt.SizeBytes > 0 {
				orphanBytes += wt.SizeBytes
			}
		}
		if wt.ConversationStatus == antigravity.ConvStatusArchived {
			archived++
		}
		if wt.HasAltered {
			dirty++
		}
		if wt.IsProjectDeleted() {
			deletedProjCount++
		}
	}

	b1 := statBadgeStyle.Render(fmt.Sprintf("📁 Total: %d (%s)", total, humanize.Bytes(uint64(totalBytes))))
	b2 := statBadgeStyle.Render(
		fmt.Sprintf("🔴 Orphaned (Deletable): %d (%s)", orphans, humanize.Bytes(uint64(orphanBytes))),
	)
	b3 := statBadgeStyle.Render(fmt.Sprintf("📦 Archived: %d", archived))
	b4 := statBadgeStyle.Render(fmt.Sprintf("🟠 Modified: %d", dirty))

	badges := []string{b1, b2, b3, b4}
	if deletedProjCount > 0 {
		b5 := statBadgeStyle.Render(fmt.Sprintf("✖ Deleted Proj: %d", deletedProjCount))
		badges = append(badges, b5)
	}

	return lipgloss.JoinHorizontal(lipgloss.Top, badges...)
}

func (m *appModel) renderTabsAndSearch() string {
	filtered := m.getFilteredWorktrees()
	countStr := fmt.Sprintf("(%d)", len(filtered))

	tabNames := []string{"Orphaned", "Archived", "All"}
	tabs := make([]string, 0, len(tabNames))

	for i, name := range tabNames {
		label := fmt.Sprintf("[%d] %s", i+1, name)
		if tabType(i) == m.activeTab {
			tabs = append(tabs, activeTabStyle.Render(label+" "+countStr))
			continue
		}
		tabs = append(tabs, inactiveTabStyle.Render(label))
	}

	tabsRendered := lipgloss.JoinHorizontal(lipgloss.Top, tabs...)

	searchBar := "   [/] Search"
	switch {
	case m.searchFocused:
		searchBar = "   Search: " + m.searchInput.View()
	case m.searchInput.Value() != "":
		searchBar = fmt.Sprintf("   Filter: %q (press Esc to clear)", m.searchInput.Value())
	}

	return lipgloss.JoinHorizontal(
		lipgloss.Center,
		tabsRendered,
		lipgloss.NewStyle().Foreground(mutedColor).Render(searchBar),
	)
}

func (m *appModel) renderTable() string {
	filtered := m.getFilteredWorktrees()
	if len(filtered) == 0 {
		return lipgloss.NewStyle().
			Foreground(mutedColor).
			Padding(2).
			Render("No worktrees found matching current filter.")
	}

	// Calculate responsive column widths
	colSel := 5           // "▶ [ ]"
	colProj := 16         // "my-app" / "legacy-api ✖"
	colDirty := 12        // "✓ Clean" / "⚠ 8 alt"
	colConv := 14         // "🔴 Orphan" / "📦 Archived"
	colSize := 8          // "819 MB"
	spacingTotal := 6 * 2 // 2 spaces between each column (7 columns = 6 gaps)

	fixedWidth := colSel + colProj + colDirty + colConv + colSize + spacingTotal
	avail := max(m.width-fixedWidth, 26)

	colName := max(avail*55/100, 14)
	colBranch := max(avail-colName, 12)

	// Header row
	headerBg := lipgloss.Color("#282A36")
	headerFg := lipgloss.Color("#FFFFFF")
	headerCell := func(text string, width int, align lipgloss.Position) string {
		return renderCell(text, cellStyle{fg: headerFg, bg: headerBg, width: width, align: align})
	}
	headerCols := []string{
		headerCell("  [ ]", colSel, lipgloss.Left),
		headerCell("PROJECT", colProj, lipgloss.Left),
		headerCell("WORKTREE", colName, lipgloss.Left),
		headerCell("BRANCH", colBranch, lipgloss.Left),
		headerCell("FILES", colDirty, lipgloss.Left),
		headerCell("CONVERSATION", colConv, lipgloss.Left),
		headerCell("SIZE", colSize, lipgloss.Right),
	}
	headerSep := lipgloss.NewStyle().Background(headerBg).Render("  ")
	headerText := strings.Join(headerCols, headerSep)
	headerPadded := padToWidthWithBg(headerText, m.width, headerBg)

	// Visible height calculation
	availableHeight := max(m.height-13, 5)

	// Scrolling logic
	if m.cursor < m.scrollOff {
		m.scrollOff = m.cursor
	}
	if m.cursor >= m.scrollOff+availableHeight {
		m.scrollOff = m.cursor - availableHeight + 1
	}

	end := min(m.scrollOff+availableHeight, len(filtered))
	rows := make([]string, 0, end-m.scrollOff+1)
	rows = append(rows, headerPadded)

	selBg := lipgloss.Color("#5A3EBD")

	for i := m.scrollOff; i < end; i++ {
		wt := filtered[i]
		isCursor := i == m.cursor

		var bg lipgloss.Color
		if isCursor {
			bg = selBg
		}

		selBox := " - "
		switch {
		case wt.Selected:
			selBox = "[✓]"
		case wt.IsOrphaned():
			selBox = "[ ]"
		}

		// Cursor & Selection column
		selColText := "  " + selBox
		selColFg := fgNormal
		switch {
		case isCursor:
			selColText = "▶ " + selBox
			selColFg = lipgloss.Color("#F1FA8C")
		case !wt.IsOrphaned():
			selColFg = mutedColor
		}

		// Status files
		filesText := "✓ Clean"
		filesFg := cleanColor
		if wt.HasAltered {
			filesText = fmt.Sprintf("⚠ %d alt", wt.GitStatus.TotalChanges)
			filesFg = dirtyColor
		}

		// Status conversation
		convText := "🔴 Orphan"
		convFg := orphanColor
		if wt.ConversationStatus == antigravity.ConvStatusArchived {
			convText = "📦 Archived"
			convFg = lipgloss.Color("#BD93F9")
		}

		textFg := fgNormal
		if isCursor {
			textFg = lipgloss.Color("#FFFFFF")
		}

		// Project text & color
		projText := wt.ProjectName
		projFg := textFg
		switch {
		case wt.IsProjectDeleted():
			projText = wt.ProjectName + " ✖"
			projFg = lipgloss.Color("#FF5555")
			if isCursor {
				projFg = lipgloss.Color("#FFB86C")
			}
		case !wt.MainRepoExists && wt.MainRepoPath != "":
			projText = wt.ProjectName + " ⚠"
			if !isCursor {
				projFg = lipgloss.Color("#FFB86C")
			}
		}

		sizeStr := wt.SizeFormatted
		if sizeStr == "" {
			sizeStr = "..."
		}

		rowCell := func(text string, fg lipgloss.Color, width int, align lipgloss.Position) string {
			return renderCell(text, cellStyle{fg: fg, bg: bg, width: width, align: align})
		}

		cols := []string{
			rowCell(selColText, selColFg, colSel, lipgloss.Left),
			rowCell(projText, projFg, colProj, lipgloss.Left),
			rowCell(wt.Name, textFg, colName, lipgloss.Left),
			rowCell(wt.Branch, textFg, colBranch, lipgloss.Left),
			rowCell(filesText, filesFg, colDirty, lipgloss.Left),
			rowCell(convText, convFg, colConv, lipgloss.Left),
			rowCell(sizeStr, textFg, colSize, lipgloss.Right),
		}

		sep := "  "
		if isCursor {
			sep = lipgloss.NewStyle().Background(bg).Render("  ")
		}

		rowText := strings.Join(cols, sep)
		if isCursor {
			rows = append(rows, padToWidthWithBg(rowText, m.width, bg))
			continue
		}
		rows = append(rows, normalRowStyle.Render(rowText))
	}

	return strings.Join(rows, "\n")
}

func (m *appModel) renderFooter() string {
	var b strings.Builder

	// Notification line
	if m.statusMsg != "" {
		if m.isErrorMsg {
			b.WriteString(errorMsgStyle.Render("✖ " + m.statusMsg))
		} else {
			b.WriteString(statusMsgStyle.Render("✔ " + m.statusMsg))
		}
		b.WriteByte('\n')
	}

	// Shortcuts
	keys := []struct {
		key  string
		desc string
	}{
		{key: "↑/↓", desc: "Navigate"},
		{key: "Space", desc: "Select"},
		{key: "Enter/v", desc: "Details"},
		{key: "d", desc: "Delete"},
		{key: "x", desc: "Delete Selected"},
		{key: "c", desc: "Clean Orphans"},
		{key: "/", desc: "Search"},
		{key: "Tab", desc: "Tabs"},
		{key: "r", desc: "Refresh"},
		{key: "q", desc: "Quit"},
	}

	pills := make([]string, 0, len(keys))
	for _, k := range keys {
		pills = append(pills, fmt.Sprintf("%s %s", helpKeyStyle.Render(k.key), helpDescStyle.Render(k.desc)))
	}

	b.WriteString(strings.Join(pills, "  "))
	return b.String()
}

func (m *appModel) getFilteredWorktrees() []*worktree.Worktree {
	res := make([]*worktree.Worktree, 0, len(m.worktrees))
	query := strings.ToLower(strings.TrimSpace(m.searchInput.Value()))

	for _, wt := range m.worktrees {
		// 1. Tab filter
		switch m.activeTab {
		case tabOrphaned:
			if !wt.IsOrphaned() {
				continue
			}
		case tabArchived:
			if wt.ConversationStatus != antigravity.ConvStatusArchived {
				continue
			}
		case tabAll:
			// show all worktrees
		}

		// 2. Search query filter
		if query != "" && !matchesSearch(wt, query) {
			continue
		}

		res = append(res, wt)
	}

	return res
}

func matchesSearch(wt *worktree.Worktree, query string) bool {
	if strings.Contains(strings.ToLower(wt.Name), query) {
		return true
	}
	if strings.Contains(strings.ToLower(wt.ProjectName), query) {
		return true
	}
	if strings.Contains(strings.ToLower(wt.Branch), query) {
		return true
	}
	isDeletedQuery := query == "deleted" || query == "missing" || query == "del"
	return isDeletedQuery && wt.IsProjectDeleted()
}

func (m *appModel) getSelectedWorktrees() []*worktree.Worktree {
	selected := []*worktree.Worktree{}
	for _, wt := range m.worktrees {
		if wt.Selected {
			selected = append(selected, wt)
		}
	}
	return selected
}

func (m *appModel) clampCursor() {
	filtered := m.getFilteredWorktrees()
	if m.cursor >= len(filtered) {
		m.cursor = len(filtered) - 1
	}
	if m.cursor < 0 {
		m.cursor = 0
	}
}

type cellStyle struct {
	fg    lipgloss.Color
	bg    lipgloss.Color
	width int
	align lipgloss.Position
}

func renderCell(text string, cs cellStyle) string {
	t := text
	if lipgloss.Width(t) > cs.width {
		t = truncate(t, cs.width)
	}
	style := lipgloss.NewStyle().Width(cs.width).MaxWidth(cs.width).Align(cs.align)
	if cs.fg != "" {
		style = style.Foreground(cs.fg)
	}
	if cs.bg != "" {
		style = style.Background(cs.bg).Bold(true)
	}
	return style.Render(t)
}

func padToWidthWithBg(s string, targetWidth int, bg lipgloss.Color) string {
	w := lipgloss.Width(s)
	if w < targetWidth {
		pad := strings.Repeat(" ", targetWidth-w)
		if bg != "" {
			return s + lipgloss.NewStyle().Background(bg).Render(pad)
		}
		return s + pad
	}
	return s
}

func truncate(s string, max int) string {
	if lipgloss.Width(s) <= max {
		return s
	}
	if max <= 3 {
		return s[:max]
	}
	res := ""
	for _, r := range s {
		if lipgloss.Width(res+string(r)) > max-3 {
			break
		}
		res += string(r)
	}
	return res + "..."
}

func openFolder(path string) error {
	absPath, err := filepath.Abs(path)
	if err != nil {
		return fmt.Errorf("resolving folder path: %w", err)
	}

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", "--", absPath)
	case "linux":
		cmd = exec.Command("xdg-open", absPath)
	case "windows":
		cmd = exec.Command("explorer", absPath)
	default:
		return nil
	}
	return cmd.Start()
}
