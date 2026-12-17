package worktree

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/t-bonatti/gorborist/internal/antigravity"
)

func TestCleanerDeleteNonOrphan(t *testing.T) {
	cleaner := NewCleaner(t.TempDir())

	statuses := []antigravity.ConversationStatus{
		antigravity.ConvStatusActive,
		antigravity.ConvStatusArchived,
	}

	for _, status := range statuses {
		wt := &Worktree{
			Name:               "protected-tree",
			ConversationStatus: status,
		}

		err := cleaner.DeleteWorktree(wt, false)
		if !errors.Is(err, ErrNotOrphaned) {
			t.Errorf("expected ErrNotOrphaned for status %s, got %v", status, err)
		}
	}
}

func TestCleanerCleanOrphanedSkipsNonOrphans(t *testing.T) {
	cleaner := NewCleaner(t.TempDir())

	list := []*Worktree{
		{
			Name:               "active-tree",
			ConversationStatus: antigravity.ConvStatusActive,
			SizeBytes:          100,
		},
		{
			Name:               "archived-tree",
			ConversationStatus: antigravity.ConvStatusArchived,
			SizeBytes:          300,
		},
	}

	deleted, freed, errs := cleaner.CleanOrphaned(list, false)
	if deleted != 0 {
		t.Errorf("expected 0 deleted, got %d", deleted)
	}
	if freed != 0 {
		t.Errorf("expected 0 freed bytes, got %d", freed)
	}
	if len(errs) != 0 {
		t.Errorf("expected 0 errors, got %d", len(errs))
	}
}

func TestCleanerRejectsPathsOutsideRootAndSymlinks(t *testing.T) {
	root := filepath.Join(t.TempDir(), "worktrees")
	if err := os.MkdirAll(filepath.Join(root, "demo"), 0o750); err != nil {
		t.Fatalf("mkdir root: %v", err)
	}

	outsideDir := t.TempDir()
	symlinkPath := filepath.Join(root, "demo", "symlink-wt")
	symlinkCreated := os.Symlink(outsideDir, symlinkPath) == nil

	cleaner := NewCleaner(root)
	fsRoot := filepath.VolumeName(root) + string(filepath.Separator)

	cases := []struct {
		name string
		path string
	}{
		{name: "empty path", path: ""},
		{name: "relative path", path: filepath.Join("demo", "wt")},
		{name: "filesystem root", path: fsRoot},
		{name: "worktrees root itself", path: root},
		{name: "outside root", path: outsideDir},
		{name: "traversal outside root", path: filepath.Join(root, "..", "escape")},
	}
	if symlinkCreated {
		cases = append(cases, struct {
			name string
			path string
		}{name: "symlink inside root", path: symlinkPath})
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wt := &Worktree{
				Name:               tc.name,
				Path:               tc.path,
				ConversationStatus: antigravity.ConvStatusOrphaned,
			}
			err := cleaner.DeleteWorktree(wt, true)
			if !errors.Is(err, ErrUnsafePath) {
				t.Errorf("expected ErrUnsafePath for %q, got %v", tc.path, err)
			}
		})
	}

	// Verify outsideDir was untouched
	if _, err := os.Stat(outsideDir); err != nil {
		t.Errorf("expected outside directory to still exist, got: %v", err)
	}
}
