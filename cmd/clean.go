package cmd

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/dustin/go-humanize"
	"github.com/spf13/cobra"
)

var (
	cleanDryRun       bool
	cleanForce        bool
	cleanIncludeDirty bool
	cleanProject      string
)

var cleanCmd = &cobra.Command{
	Use:   "clean",
	Short: "Remove orphaned Antigravity worktrees to reclaim disk space",
	Long: `Automatically removes all worktrees whose conversations have been deleted in Antigravity.
By default, worktrees with uncommitted changes (dirty) are skipped for safety,
unless --include-dirty is explicitly specified.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := antigravity.NewClient(antigravityHome, configHome)
		scanner := worktree.NewScanner(client)
		cleaner := worktree.NewCleaner(client.WorktreesRoot())

		items, err := scanner.ScanAll()
		if err != nil {
			return fmt.Errorf("scanning worktrees: %w", err)
		}

		candidates := []*worktree.Worktree{}
		var totalBytes int64

		for _, wt := range items {
			if !wt.IsOrphaned() {
				continue
			}
			if wt.HasAltered && !cleanIncludeDirty {
				fmt.Printf("Skipping %s/%s (has uncommitted changes). Use --include-dirty to force.\n", wt.ProjectName, wt.Name)
				continue
			}
			if cleanProject != "" && !strings.EqualFold(wt.ProjectName, cleanProject) {
				continue
			}
			candidates = append(candidates, wt)
			totalBytes += wt.SizeBytes
		}

		if len(candidates) == 0 {
			fmt.Println("No orphaned worktrees eligible for cleanup.")
			return nil
		}

		fmt.Printf("\nFound %d orphaned worktrees eligible for deletion (total: %s):\n",
			len(candidates), humanize.Bytes(uint64(totalBytes)))
		for _, wt := range candidates {
			fmt.Printf(" - %s/%s (%s)\n", wt.ProjectName, wt.Name, wt.SizeFormatted)
		}
		fmt.Println()

		if cleanDryRun {
			fmt.Println("[dry-run] No changes were made.")
			return nil
		}

		if !cleanForce {
			fmt.Printf("Are you sure you want to delete these %d worktrees and free %s? [y/N]: ",
				len(candidates), humanize.Bytes(uint64(totalBytes)))
			reader := bufio.NewReader(os.Stdin)
			ans, err := reader.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return fmt.Errorf("reading confirmation input: %w", err)
			}
			ans = strings.TrimSpace(strings.ToLower(ans))
			if ans != "y" && ans != "yes" {
				fmt.Println("Operation cancelled.")
				return nil
			}
		}

		deleted, freed, errs := cleaner.CleanOrphaned(candidates, !cleanIncludeDirty)
		fmt.Printf("\nCleanup complete: %d deleted, %s freed!\n", deleted, humanize.Bytes(uint64(freed)))

		if len(errs) > 0 {
			return fmt.Errorf("failed to delete %d worktree(s):\n%w", len(errs), errors.Join(errs...))
		}

		return nil
	},
}

func init() {
	rootCmd.AddCommand(cleanCmd)
	cleanCmd.Flags().BoolVar(&cleanDryRun, "dry-run", false, "Simulate cleanup without deleting any files")
	cleanCmd.Flags().BoolVarP(&cleanForce, "force", "f", false, "Execute cleanup without confirmation prompt")
	cleanCmd.Flags().BoolVar(&cleanIncludeDirty, "include-dirty", false, "Include worktrees with uncommitted changes")
	cleanCmd.Flags().StringVar(&cleanProject, "project", "", "Clean only worktrees of specified project")
}
