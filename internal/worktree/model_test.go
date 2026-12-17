package worktree

import (
	"testing"

	"github.com/t-bonatti/gorborist/internal/antigravity"
	"github.com/t-bonatti/gorborist/internal/git"
)

func TestWorktreeIsOrphaned(t *testing.T) {
	wtOrphan := &Worktree{
		ConversationStatus: antigravity.ConvStatusOrphaned,
	}
	if !wtOrphan.IsOrphaned() {
		t.Errorf("expected IsOrphaned to be true")
	}

	wtActive := &Worktree{
		ConversationStatus: antigravity.ConvStatusActive,
	}
	if wtActive.IsOrphaned() {
		t.Errorf("expected IsOrphaned to be false")
	}

	wtArchived := &Worktree{
		ConversationStatus: antigravity.ConvStatusArchived,
	}
	if wtArchived.IsOrphaned() {
		t.Errorf("expected IsOrphaned to be false for archived")
	}
}

func TestWorktreeIsProjectDeleted(t *testing.T) {
	wtDeleted := &Worktree{
		ProjectStatus: antigravity.ProjectStatusDeleted,
	}
	if !wtDeleted.IsProjectDeleted() {
		t.Errorf("expected IsProjectDeleted to be true for Deleted")
	}

	wtUnknown := &Worktree{
		ProjectStatus: antigravity.ProjectStatusUnknown,
	}
	if !wtUnknown.IsProjectDeleted() {
		t.Errorf("expected IsProjectDeleted to be true for Unknown")
	}

	wtActive := &Worktree{
		ProjectStatus: antigravity.ProjectStatusActive,
	}
	if wtActive.IsProjectDeleted() {
		t.Errorf("expected IsProjectDeleted to be false for Active")
	}

	wtInactive := &Worktree{
		ProjectStatus: antigravity.ProjectStatusInactive,
	}
	if wtInactive.IsProjectDeleted() {
		t.Errorf("expected IsProjectDeleted to be false for Inactive")
	}
}

func TestWorktreeSummaryString(t *testing.T) {
	wt := &Worktree{
		ProjectName:        "demo",
		Name:               "feature-test",
		Branch:             "main",
		HasAltered:         true,
		GitStatus:          git.StatusInfo{TotalChanges: 3},
		ConversationStatus: antigravity.ConvStatusOrphaned,
		ProjectStatus:      antigravity.ProjectStatusActive,
		SizeBytes:          1024 * 1024 * 50,
	}

	summary := wt.SummaryString()
	if summary == "" {
		t.Errorf("expected non-empty summary")
	}
}
