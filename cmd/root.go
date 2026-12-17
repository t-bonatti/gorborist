package cmd

import (
	"fmt"
	"os"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/tui"
	"github.com/t-bonatti/gorborist/internal/worktree"

	"github.com/spf13/cobra"
)

var (
	antigravityHome string
	configHome      string
)

var rootCmd = &cobra.Command{
	Use:           "gorborist",
	Short:         "Antigravity Git Worktree Manager",
	SilenceErrors: true,
	SilenceUsage:  true,
	Long: `gorborist is a manager for git worktrees created by Google Antigravity.
It allows discovering all worktrees, checking for uncommitted changes (dirty),
inspecting whether the conversation or project is still active in Antigravity,
and safely removing orphaned worktrees to reclaim disk space.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		client := antigravity.NewClient(antigravityHome, configHome)
		scanner := worktree.NewScanner(client)
		cleaner := worktree.NewCleaner(client.WorktreesRoot())

		return tui.Run(scanner, cleaner)
	},
}

// Execute runs the root CLI command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().StringVar(
		&antigravityHome,
		"antigravity-home",
		"",
		"Antigravity application data directory (default: ~/.gemini/antigravity)",
	)
	rootCmd.PersistentFlags().StringVar(
		&configHome,
		"config-home",
		"",
		"Antigravity configuration directory (default: ~/.gemini/config)",
	)
}
