package git

import (
	"os"
	"path/filepath"
	"testing"
)

func TestFallbackMainRepoFromDotGit(t *testing.T) {
	tmpDir := t.TempDir()
	dotGitPath := filepath.Join(tmpDir, ".git")

	content := "gitdir: /Users/test/projects/myrepo/.git/worktrees/feature-x\n"
	if err := os.WriteFile(dotGitPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test .git file: %v", err)
	}

	mainRepo := fallbackMainRepoFromDotGit(dotGitPath)
	expected := filepath.FromSlash("/Users/test/projects/myrepo")
	if mainRepo != expected {
		t.Errorf("expected %q, got %q", expected, mainRepo)
	}
}

func TestFallbackMainRepoFromDotGitInvalid(t *testing.T) {
	tmpDir := t.TempDir()
	dotGitPath := filepath.Join(tmpDir, ".git")

	content := "invalid content without gitdir"
	if err := os.WriteFile(dotGitPath, []byte(content), 0644); err != nil {
		t.Fatalf("failed to write test .git file: %v", err)
	}

	mainRepo := fallbackMainRepoFromDotGit(dotGitPath)
	if mainRepo != "" {
		t.Errorf("expected empty string for invalid .git, got %q", mainRepo)
	}
}

func TestRemoveWorktreeFailsWithoutDeletingWhenMainRepoMissing(t *testing.T) {
	wtDir := t.TempDir()
	missingRepo := filepath.Join(t.TempDir(), "does-not-exist")

	err := RemoveWorktree(missingRepo, wtDir, true)
	if err == nil {
		t.Fatalf("expected error when main repo does not exist")
	}

	// Directory must remain untouched (no os.RemoveAll fallback)
	if _, statErr := os.Stat(wtDir); statErr != nil {
		t.Errorf("expected worktree dir to remain untouched when main repo is missing, got: %v", statErr)
	}
}

func TestRemoveWorktreeWithRealGitRepo(t *testing.T) {
	mainRepo := t.TempDir()
	wtDir := filepath.Join(t.TempDir(), "wt-feature")

	gitSteps := [][]string{
		{"init"},
		{"config", "user.email", "test@example.com"},
		{"config", "user.name", "Test User"},
		{"commit", "--allow-empty", "-m", "init"},
		{"worktree", "add", "-b", "feature", wtDir},
	}
	for _, args := range gitSteps {
		if _, err := runGit(mainRepo, args...); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}

	if err := RemoveWorktree(mainRepo, wtDir, true); err != nil {
		t.Fatalf("RemoveWorktree failed: %v", err)
	}

	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Errorf("expected worktree directory to be removed by git, stat err=%v", err)
	}
}
