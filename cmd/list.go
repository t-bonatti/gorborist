package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/charmbracelet/lipgloss"
	"github.com/spf13/cobra"
)

var (
	jsonOutput  bool
	orphansOnly bool
	dirtyOnly   bool
	fastMode    bool
	filterProj  string
)

var listCmd = &cobra.Command{
	Use:   "list",
	Short: "List orphaned and archived Antigravity worktrees in terminal table or JSON format",
	RunE: func(cmd *cobra.Command, args []string) error {
		client := antigravity.NewClient(antigravityHome, configHome)
		scanner := worktree.NewScanner(client)

		var items []*worktree.Worktree
		var err error

		if fastMode {
			items, err = scanner.ScanMetadata()
		} else {
			items, err = scanner.ScanAll()
		}

		if err != nil {
			return fmt.Errorf("scanning worktrees: %w", err)
		}

		// Apply filters
		filtered := make([]*worktree.Worktree, 0, len(items))
		for _, wt := range items {
			if orphansOnly && !wt.IsOrphaned() {
				continue
			}
			if dirtyOnly && !wt.HasAltered {
				continue
			}
			if filterProj != "" && !strings.EqualFold(wt.ProjectName, filterProj) {
				continue
			}
			filtered = append(filtered, wt)
		}

		if jsonOutput {
			data, err := json.MarshalIndent(filtered, "", "  ")
			if err != nil {
				return fmt.Errorf("marshaling worktrees to json: %w", err)
			}
			fmt.Println(string(data))
			return nil
		}

		// Terminal printout
		fmt.Printf("\n🌳 Found %d worktrees:\n\n", len(filtered))

		colProj := 18
		colName := 34
		colBranch := 28
		colFiles := 14
		colConv := 14
		colSize := 10

		headerCols := []string{
			renderCell("PROJECT", colProj, lipgloss.Left),
			renderCell("WORKTREE", colName, lipgloss.Left),
			renderCell("BRANCH", colBranch, lipgloss.Left),
			renderCell("FILES", colFiles, lipgloss.Left),
			renderCell("CONVERSATION", colConv, lipgloss.Left),
			renderCell("SIZE", colSize, lipgloss.Right),
		}
		header := strings.Join(headerCols, "  ")

		headerStyle := lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("#FFFFFF")).
			Background(lipgloss.Color("#44475A"))
		fmt.Println(headerStyle.Render(header))

		for _, wt := range filtered {
			filesStr := "✓ Clean"
			if wt.HasAltered {
				filesStr = fmt.Sprintf("⚠ %d altered", wt.GitStatus.TotalChanges)
			}

			convStr := string(wt.ConversationStatus)
			projStr := wt.ProjectName
			if wt.IsProjectDeleted() {
				projStr += " ✖"
			}

			sizeStr := wt.SizeFormatted
			if sizeStr == "" {
				sizeStr = "..."
			}

			rowCols := []string{
				renderCell(projStr, colProj, lipgloss.Left),
				renderCell(wt.Name, colName, lipgloss.Left),
				renderCell(wt.Branch, colBranch, lipgloss.Left),
				renderCell(filesStr, colFiles, lipgloss.Left),
				renderCell(convStr, colConv, lipgloss.Left),
				renderCell(sizeStr, colSize, lipgloss.Right),
			}
			fmt.Println(strings.Join(rowCols, "  "))
		}
		fmt.Println()

		return nil
	},
}

func renderCell(text string, width int, align lipgloss.Position) string {
	t := text
	if lipgloss.Width(t) > width {
		t = truncateStr(t, width)
	}
	return lipgloss.NewStyle().Width(width).MaxWidth(width).Align(align).Render(t)
}

func truncateStr(s string, max int) string {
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

func init() {
	rootCmd.AddCommand(listCmd)
	listCmd.Flags().BoolVar(&jsonOutput, "json", false, "Output results in JSON format")
	listCmd.Flags().BoolVar(&orphansOnly, "orphans", false, "Filter only orphaned worktrees (conversation deleted)")
	listCmd.Flags().BoolVar(&dirtyOnly, "dirty", false, "Filter only worktrees with uncommitted changes")
	listCmd.Flags().BoolVar(&fastMode, "fast", false, "Instant listing (skips slow disk size calculation)")
	listCmd.Flags().StringVar(&filterProj, "project", "", "Filter by project name")
}
