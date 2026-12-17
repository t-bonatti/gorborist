package git

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CommitInfo holds metadata about the latest commit.
type CommitInfo struct {
	Hash         string
	Subject      string
	RelativeTime string
	Date         string
}

// FileChange represents a single changed file in a worktree.
type FileChange struct {
	Status string // e.g. "M", "A", "D", "??"
	Path   string
}

// StatusInfo holds git status information for a worktree.
type StatusInfo struct {
	IsDirty        bool
	TotalChanges   int
	ModifiedCount  int
	UntrackedCount int
	StagedCount    int
	Changes        []FileChange
}

// WorktreeGitInfo holds complete git metadata for a worktree.
type WorktreeGitInfo struct {
	Branch       string
	MainRepoPath string
	LatestCommit CommitInfo
	Status       StatusInfo
}

// CheckWorktree parses git info from the worktree directory.
func CheckWorktree(path string) (*WorktreeGitInfo, error) {
	dotGit := filepath.Join(path, ".git")
	if _, err := os.Stat(dotGit); err != nil {
		return nil, fmt.Errorf("not a git worktree: %w", err)
	}

	info := &WorktreeGitInfo{}

	// 1. Get branch
	info.Branch = "unknown"
	if branch, err := runGit(path, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		info.Branch = strings.TrimSpace(branch)
	}

	// 2. Get main repo path via git common-dir
	info.MainRepoPath = fallbackMainRepoFromDotGit(dotGit)
	if commonDir, err := runGit(path, "rev-parse", "--path-format=absolute", "--git-common-dir"); err == nil {
		cleanCommon := strings.TrimSpace(commonDir)
		info.MainRepoPath = cleanCommon
		// Usually <mainRepo>/.git
		if filepath.Base(cleanCommon) == ".git" {
			info.MainRepoPath = filepath.Dir(cleanCommon)
		}
	}

	// 3. Get latest commit
	commitOut, err := runGit(path, "log", "-1", "--pretty=format:%h%x00%s%x00%cr%x00%ci")
	if err == nil && len(commitOut) > 0 {
		parts := strings.Split(commitOut, "\x00")
		if len(parts) >= 4 {
			info.LatestCommit = CommitInfo{
				Hash:         parts[0],
				Subject:      parts[1],
				RelativeTime: parts[2],
				Date:         parts[3],
			}
		}
	}

	// 4. Get status
	status, err := GetStatus(path)
	if err == nil {
		info.Status = status
	}

	return info, nil
}

// GetStatus checks if worktree has modified, added, untracked, or deleted files.
func GetStatus(path string) (StatusInfo, error) {
	out, err := runGit(path, "status", "--porcelain")
	if err != nil {
		return StatusInfo{}, fmt.Errorf("git status: %w", err)
	}

	res := StatusInfo{
		Changes: []FileChange{},
	}
	lines := strings.SplitSeq(strings.TrimSpace(out), "\n")
	for line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}

		res.TotalChanges++
		status := ""
		filePath := ""

		if len(line) >= 3 {
			status = strings.TrimSpace(line[:2])
			filePath = strings.TrimSpace(line[3:])
		} else {
			status = line
		}

		if strings.HasPrefix(status, "?") {
			res.UntrackedCount++
		} else {
			res.ModifiedCount++
		}

		res.Changes = append(res.Changes, FileChange{
			Status: status,
			Path:   filePath,
		})
	}

	res.IsDirty = res.TotalChanges > 0
	return res, nil
}

// GetDiff returns diff output for changed files.
func GetDiff(path string) (string, error) {
	out, err := runGit(path, "diff", "HEAD")
	if err != nil || strings.TrimSpace(out) == "" {
		// Try diff without HEAD in case HEAD doesn't exist
		out, err = runGit(path, "diff")
	}
	return out, err
}

// RemoveWorktree deletes the worktree exclusively via git worktree remove and prune.
func RemoveWorktree(mainRepo, worktreePath string, force bool) error {
	if mainRepo == "" {
		return fmt.Errorf("main repository path is unknown; remove worktree %q manually", worktreePath)
	}
	if fi, err := os.Stat(mainRepo); err != nil || !fi.IsDir() {
		return fmt.Errorf("main repository %q not found on disk; remove worktree %q manually", mainRepo, worktreePath)
	}

	absPath, err := filepath.Abs(worktreePath)
	if err != nil {
		return fmt.Errorf("resolving worktree path: %w", err)
	}

	args := []string{"worktree", "remove"}
	if force {
		// Double --force lets git remove dirty worktrees and worktrees with submodules.
		args = append(args, "--force", "--force")
	}
	args = append(args, "--", absPath)

	if _, err := runGitWithTimeout(mainRepo, 5*time.Minute, args...); err != nil {
		return fmt.Errorf("git worktree remove: %w", err)
	}

	_, _ = runGit(mainRepo, "worktree", "prune")
	return nil
}

func fallbackMainRepoFromDotGit(dotGitPath string) string {
	data, err := os.ReadFile(dotGitPath)
	if err != nil {
		return ""
	}
	content := strings.TrimSpace(string(data))
	const prefix = "gitdir:"
	if after, ok := strings.CutPrefix(content, prefix); ok {
		gitdir := filepath.ToSlash(strings.TrimSpace(after))
		if before, _, ok := strings.Cut(gitdir, "/.git/worktrees/"); ok {
			return filepath.FromSlash(before)
		}
	}
	return ""
}

func runGit(dir string, args ...string) (string, error) {
	return runGitWithTimeout(dir, 10*time.Second, args...)
}

func runGitWithTimeout(dir string, timeout time.Duration, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%w: %s", err, msg)
		}
		return "", err
	}

	return stdout.String(), nil
}
