package worktree

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/git"

	"github.com/dustin/go-humanize"
)

type scanTarget struct {
	projectName  string
	worktreeName string
	fullPath     string
}

// Scanner scans the disk for Antigravity worktrees.
type Scanner struct {
	client *antigravity.Client
}

// NewScanner creates a new Scanner instance.
func NewScanner(client *antigravity.Client) *Scanner {
	return &Scanner{client: client}
}

// ScanMetadata discovers all worktrees and loads git/conversation/project metadata quickly without walking disk sizes.
func (s *Scanner) ScanMetadata() ([]*Worktree, error) {
	projects, err := s.client.LoadProjects()
	if err != nil {
		projects = make(map[string]*antigravity.ProjectInfo)
	}

	convByWorkspace, err := s.client.LoadConversations(projects)
	if err != nil {
		return nil, fmt.Errorf("failed to load Antigravity conversations (refusing to mark worktrees as orphaned): %w", err)
	}

	worktreesRoot := s.client.WorktreesRoot()
	projectEntries, err := os.ReadDir(worktreesRoot)
	if err != nil {
		return nil, fmt.Errorf("failed to read worktrees root %s: %w", worktreesRoot, err)
	}

	targets := []scanTarget{}
	for _, pEntry := range projectEntries {
		if !pEntry.IsDir() {
			continue
		}
		projectName := pEntry.Name()
		projectDirPath := filepath.Join(worktreesRoot, projectName)

		wtEntries, err := os.ReadDir(projectDirPath)
		if err != nil {
			continue
		}

		for _, wtEntry := range wtEntries {
			if !wtEntry.IsDir() {
				continue
			}
			wtName := wtEntry.Name()
			wtPath := filepath.Join(projectDirPath, wtName)

			// Verify it has .git
			if _, err := os.Stat(filepath.Join(wtPath, ".git")); err == nil {
				targets = append(targets, scanTarget{
					projectName:  projectName,
					worktreeName: wtName,
					fullPath:     wtPath,
				})
			}
		}
	}

	numWorkers := min(len(targets), 8)
	if numWorkers <= 0 {
		return []*Worktree{}, nil
	}

	jobs := make(chan scanTarget, len(targets))
	results := make(chan *Worktree, len(targets))
	var wg sync.WaitGroup

	for range numWorkers {
		wg.Go(func() {
			for target := range jobs {
				if wt := s.processWorktreeMetadata(target, projects, convByWorkspace); wt != nil {
					results <- wt
				}
			}
		})
	}

	for _, t := range targets {
		jobs <- t
	}
	close(jobs)

	wg.Wait()
	close(results)

	list := make([]*Worktree, 0, len(targets))
	for wt := range results {
		list = append(list, wt)
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].ProjectName == list[j].ProjectName {
			return list[i].Name < list[j].Name
		}
		return list[i].ProjectName < list[j].ProjectName
	})

	return list, nil
}

// ScanAll discovers all worktrees and computes full disk sizes synchronously.
func (s *Scanner) ScanAll() ([]*Worktree, error) {
	list, err := s.ScanMetadata()
	if err != nil {
		return nil, err
	}

	numWorkers := min(len(list), 8)
	if numWorkers > 0 {
		jobs := make(chan *Worktree, len(list))
		var wg sync.WaitGroup

		for range numWorkers {
			wg.Go(func() {
				for wt := range jobs {
					s.CalculateSize(wt)
				}
			})
		}

		for _, wt := range list {
			jobs <- wt
		}
		close(jobs)
		wg.Wait()
	}

	return list, nil
}

// ComputeSize returns the disk size in bytes and its human-readable representation
// for the given directory without mutating any Worktree struct.
func (s *Scanner) ComputeSize(path string) (int64, string) {
	size := calculateDirSize(path)
	return size, humanize.Bytes(uint64(size))
}

// CalculateSize computes the disk size for a single worktree.
func (s *Scanner) CalculateSize(wt *Worktree) {
	wt.SizeBytes, wt.SizeFormatted = s.ComputeSize(wt.Path)
}

func (s *Scanner) processWorktreeMetadata(
	target scanTarget,
	projects map[string]*antigravity.ProjectInfo,
	convByWorkspace map[string]*antigravity.ConversationInfo,
) *Worktree {
	// 1. Antigravity Conversation (skip active conversations since they cannot be altered)
	canonicalPath, err := filepath.EvalSymlinks(target.fullPath)
	if err != nil {
		canonicalPath = filepath.Clean(target.fullPath)
	}

	conv := convByWorkspace[canonicalPath]
	if conv == nil {
		conv = convByWorkspace[filepath.Clean(target.fullPath)]
	}

	if conv != nil && conv.Status == antigravity.ConvStatusActive {
		return nil
	}

	wt := &Worktree{
		ProjectName:        target.projectName,
		Name:               target.worktreeName,
		Path:               target.fullPath,
		SizeBytes:          -1,
		SizeFormatted:      "...",
		ConversationStatus: antigravity.ConvStatusOrphaned,
		ProjectStatus:      antigravity.ProjectStatusDeleted,
	}

	if conv != nil {
		wt.Conversation = conv
		wt.ConversationStatus = conv.Status
		wt.LastActivity = conv.LastModified
	}

	// 2. Git metadata
	if gitInfo, err := git.CheckWorktree(target.fullPath); err == nil {
		wt.Branch = gitInfo.Branch
		wt.MainRepoPath = gitInfo.MainRepoPath
		wt.Commit = gitInfo.LatestCommit
		wt.GitStatus = gitInfo.Status
		wt.HasAltered = gitInfo.Status.IsDirty
	}

	// 3. Antigravity Project
	matchedProject := projects[target.projectName]
	if matchedProject == nil && wt.Conversation != nil && wt.Conversation.ProjectID != "" {
		matchedProject = projects[wt.Conversation.ProjectID]
	}

	if matchedProject != nil {
		wt.Project = matchedProject
		wt.ProjectStatus = matchedProject.Status
	}

	// 4. Main Repository existence check on disk
	if wt.MainRepoPath != "" {
		fi, err := os.Stat(wt.MainRepoPath)
		wt.MainRepoExists = err == nil && fi.IsDir()
	}

	// Fallback activity time
	if wt.LastActivity.IsZero() {
		if info, err := os.Stat(target.fullPath); err == nil {
			wt.LastActivity = info.ModTime()
		}
	}

	return wt
}

func calculateDirSize(path string) int64 {
	var total int64
	_ = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.Type().IsRegular() {
			if info, err := d.Info(); err == nil {
				total += info.Size()
			}
		}
		return nil
	})
	return total
}
