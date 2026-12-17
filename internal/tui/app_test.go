package tui

import (
	"strings"
	"testing"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/worktree"

	tea "github.com/charmbracelet/bubbletea"
)

func TestAsyncDeletionStateMachine(t *testing.T) {
	wt1 := &worktree.Worktree{
		ProjectName:        "demo",
		Name:               "big-repo-1",
		Path:               "/tmp/demo/big-repo-1",
		SizeBytes:          1024 * 1024 * 500,
		SizeFormatted:      "500 MB",
		ConversationStatus: antigravity.ConvStatusOrphaned,
		Selected:           true,
	}
	wt2 := &worktree.Worktree{
		ProjectName:        "demo",
		Name:               "big-repo-2",
		Path:               "/tmp/demo/big-repo-2",
		SizeBytes:          1024 * 1024 * 250,
		SizeFormatted:      "250 MB",
		ConversationStatus: antigravity.ConvStatusOrphaned,
		Selected:           true,
	}

	m := newAppModel(nil, worktree.NewCleaner(""))
	m.width = 120
	m.height = 40
	m.isLoading = false
	m.worktrees = []*worktree.Worktree{wt1, wt2}
	m.viewMode = modeConfirm
	m.confirmModel = newConfirmSelected(2, "750 MB", 120, 40)

	// Confirming starts async deletion immediately instead of blocking
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'y'}})
	if cmd == nil {
		t.Fatalf("expected non-nil command to start async deletion")
	}
	if m.viewMode != modeDeleting {
		t.Fatalf("expected modeDeleting, got %v", m.viewMode)
	}
	if m.deleteCurrent != wt1 || m.deleteTotal != 2 || len(m.deleteQueue) != 1 {
		t.Fatalf(
			"unexpected deletion state: current=%v total=%d queue=%d",
			m.deleteCurrent,
			m.deleteTotal,
			len(m.deleteQueue),
		)
	}

	view := m.View()
	if !strings.Contains(view, "DELETING WORKTREES...") || !strings.Contains(view, "big-repo-1") {
		t.Errorf("expected deleting progress modal in view, got:\n%s", view)
	}

	// Regular keys during deletion should not leave modeDeleting
	_, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'q'}})
	if m.viewMode != modeDeleting {
		t.Fatalf("expected modeDeleting to ignore 'q' while deleting")
	}

	// Complete first item
	_, cmd = m.Update(deleteOneDoneMsg{wt: wt1, err: nil})
	if cmd == nil {
		t.Fatalf("expected next deletion command after first item")
	}
	if m.viewMode != modeDeleting || m.deleteCurrent != wt2 || m.deleteDone != 1 {
		t.Fatalf("unexpected state after first item: mode=%v current=%v done=%d", m.viewMode, m.deleteCurrent, m.deleteDone)
	}
	if len(m.worktrees) != 1 {
		t.Fatalf("expected wt1 to be removed immediately from list, got %d items", len(m.worktrees))
	}

	// Complete second item
	_, cmd = m.Update(deleteOneDoneMsg{wt: wt2, err: nil})
	if cmd == nil {
		t.Fatalf("expected reload command after batch completion")
	}
	if m.viewMode != modeList {
		t.Fatalf("expected modeList after finishing deletion, got %v", m.viewMode)
	}
	if m.isErrorMsg {
		t.Errorf("expected no error flag, got status=%q", m.statusMsg)
	}
	if !strings.Contains(m.statusMsg, "Deleted 2 worktrees") {
		t.Errorf("unexpected completion status message: %q", m.statusMsg)
	}
}

func TestCalculateSizeConcurrentWithView(t *testing.T) {
	wtDir := t.TempDir()
	wt := &worktree.Worktree{
		ProjectName:        "demo",
		Name:               "wt-1",
		Path:               wtDir,
		SizeBytes:          -1,
		SizeFormatted:      "...",
		ConversationStatus: antigravity.ConvStatusOrphaned,
	}

	m := newAppModel(worktree.NewScanner(nil), worktree.NewCleaner(""))
	m.width = 100
	m.height = 30
	m.isLoading = false
	m.worktrees = []*worktree.Worktree{wt}

	cmd := m.calculateSizeCmd(wt.Path)
	done := make(chan tea.Msg, 1)
	go func() {
		done <- cmd()
	}()

	// Render while background size computation runs (verified with -race)
	_ = m.View()

	msg := <-done
	_, _ = m.Update(msg)

	if wt.SizeBytes < 0 || wt.SizeFormatted == "..." {
		t.Errorf("expected computed size after sizeComputedMsg, got bytes=%d formatted=%q", wt.SizeBytes, wt.SizeFormatted)
	}
}

func TestTinyTerminalDimensionsDoNotPanic(t *testing.T) {
	wt := &worktree.Worktree{
		ProjectName:        "demo",
		Name:               "wt-1",
		Path:               t.TempDir(),
		SizeFormatted:      "10 MB",
		ConversationStatus: antigravity.ConvStatusOrphaned,
	}

	dm := newDetailsModel(wt, 5, 4)
	if dm.viewport.Width <= 0 || dm.viewport.Height <= 0 {
		t.Errorf("expected positive viewport dimensions, got %dx%d", dm.viewport.Width, dm.viewport.Height)
	}
	if dm.View() == "" {
		t.Errorf("expected non-empty details view")
	}

	dm.setSize(3, 2)
	if dm.viewport.Width <= 0 || dm.viewport.Height <= 0 {
		t.Errorf("expected positive viewport dimensions after resize, got %dx%d", dm.viewport.Width, dm.viewport.Height)
	}

	cm := newConfirmSingle(wt, 5, 4)
	if cm.View() == "" {
		t.Errorf("expected non-empty confirm view")
	}
}
