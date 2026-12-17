package worktree

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/t-bonatti/gorborist/internal/git"
)

var (
	// ErrNotOrphaned is returned when attempting to delete a worktree whose conversation still exists in Antigravity.
	ErrNotOrphaned = errors.New("only orphaned worktrees can be removed")
	// ErrUnsafePath is returned when a worktree path is a symlink or falls outside the allowed worktrees root.
	ErrUnsafePath = errors.New("unsafe worktree path")
)

// Cleaner provides operations to delete worktrees and clean disk space.
type Cleaner struct {
	worktreesRoot string
}

// NewCleaner creates a Cleaner scoped to the given worktreesRoot directory.
func NewCleaner(worktreesRoot string) *Cleaner {
	return &Cleaner{worktreesRoot: worktreesRoot}
}

// DeleteWorktree removes a single worktree safely via Git.
// Only orphaned worktrees within worktreesRoot can be deleted; os.RemoveAll is never called.
func (c *Cleaner) DeleteWorktree(wt *Worktree, force bool) error {
	if !wt.IsOrphaned() {
		return fmt.Errorf("cannot delete worktree: %w (conversation is %s)", ErrNotOrphaned, wt.ConversationStatus)
	}

	if err := c.validateWorktreePath(wt.Path); err != nil {
		return err
	}

	return git.RemoveWorktree(wt.MainRepoPath, wt.Path, force)
}

func (c *Cleaner) validateWorktreePath(targetPath string) error {
	if targetPath == "" {
		return fmt.Errorf("%w: empty path", ErrUnsafePath)
	}

	cleanTarget := filepath.Clean(targetPath)
	if !filepath.IsAbs(cleanTarget) || filepath.Dir(cleanTarget) == cleanTarget {
		return fmt.Errorf("%w: path %q must be an absolute non-root path", ErrUnsafePath, targetPath)
	}

	if fi, err := os.Lstat(cleanTarget); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%w: refusing to delete symlink %q", ErrUnsafePath, cleanTarget)
	}

	if c.worktreesRoot == "" {
		return nil
	}

	cleanRoot := filepath.Clean(c.worktreesRoot)
	if resolvedRoot, err := filepath.EvalSymlinks(cleanRoot); err == nil {
		cleanRoot = resolvedRoot
	}
	if resolvedParent, err := filepath.EvalSymlinks(filepath.Dir(cleanTarget)); err == nil {
		cleanTarget = filepath.Join(resolvedParent, filepath.Base(cleanTarget))
	}

	rel, err := filepath.Rel(cleanRoot, cleanTarget)
	if err != nil {
		return fmt.Errorf("%w: resolving relative path: %w", ErrUnsafePath, err)
	}
	if rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return fmt.Errorf("%w: %q is outside worktrees root %q", ErrUnsafePath, targetPath, c.worktreesRoot)
	}

	return nil
}

// CleanOrphaned removes all orphaned worktrees.
// If skipDirty is true, any worktrees with uncommitted changes will be skipped.
func (c *Cleaner) CleanOrphaned(list []*Worktree, skipDirty bool) (int, int64, []error) {
	var deletedCount int
	var reclaimedBytes int64
	errs := []error{}

	for _, wt := range list {
		if !wt.IsOrphaned() {
			continue
		}

		if skipDirty && wt.HasAltered {
			continue
		}

		size := wt.SizeBytes
		if err := c.DeleteWorktree(wt, true); err != nil {
			errs = append(errs, fmt.Errorf("%s/%s: %w", wt.ProjectName, wt.Name, err))
			continue
		}

		deletedCount++
		if size > 0 {
			reclaimedBytes += size
		}
	}

	return deletedCount, reclaimedBytes, errs
}
