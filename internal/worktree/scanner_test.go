package worktree

import (
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/t-bonatti/gorborist/internal/antigravity"

	_ "modernc.org/sqlite"
)

func TestScanMetadataExcludesActiveWorktrees(t *testing.T) {
	tmpDir := t.TempDir()
	agHome := filepath.Join(tmpDir, "antigravity")
	cfgHome := filepath.Join(tmpDir, "config")
	wtRoot := filepath.Join(agHome, "worktrees", "demo")

	wtActive := filepath.Join(wtRoot, "wt-active")
	wtArchived := filepath.Join(wtRoot, "wt-archived")
	wtOrphan := filepath.Join(wtRoot, "wt-orphan")

	for _, dir := range []string{wtActive, wtArchived, wtOrphan} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", dir, err)
		}
		dotGit := filepath.Join(dir, ".git")
		if err := os.WriteFile(dotGit, []byte("gitdir: /nonexistent/.git/worktrees/x\n"), 0o644); err != nil {
			t.Fatalf("write .git in %s: %v", dir, err)
		}
	}

	activeCanonical, err := filepath.EvalSymlinks(wtActive)
	if err != nil {
		activeCanonical = wtActive
	}
	archivedCanonical, err := filepath.EvalSymlinks(wtArchived)
	if err != nil {
		archivedCanonical = wtArchived
	}

	dbPath := filepath.Join(agHome, "conversation_summaries.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	_, err = db.Exec(`
		CREATE TABLE conversation_summaries (
			conversation_id text PRIMARY KEY,
			title text NOT NULL DEFAULT "",
			preview text NOT NULL DEFAULT "",
			status text NOT NULL DEFAULT "",
			project_id text NOT NULL DEFAULT "",
			workspace_uris text NOT NULL,
			not_fully_idle numeric NOT NULL DEFAULT 0,
			last_modified_time datetime NOT NULL
		);
		CREATE TABLE conversations_fts (
			conversation_id text,
			archived numeric
		);
	`)
	if err != nil {
		t.Fatalf("init sqlite schema: %v", err)
	}

	toFileURIJSON := func(p string) string {
		slashPath := filepath.ToSlash(p)
		if !strings.HasPrefix(slashPath, "/") {
			slashPath = "/" + slashPath
		}
		uri := (&url.URL{Scheme: "file", Path: slashPath}).String()
		b, err := json.Marshal([]string{uri})
		if err != nil {
			t.Fatalf("marshal uri: %v", err)
		}
		return string(b)
	}

	_, err = db.Exec(
		`INSERT INTO conversation_summaries VALUES
			('c-active', 'Active Chat', '', 'CASCADE_RUN_STATUS_IDLE', 'p-1', ?, 0, '2026-10-24 12:00:00'),
			('c-archived', 'Archived Chat', '', 'CASCADE_RUN_STATUS_IDLE', 'p-1', ?, 0, '2026-10-24 11:00:00')`,
		toFileURIJSON(activeCanonical),
		toFileURIJSON(archivedCanonical),
	)
	if err != nil {
		t.Fatalf("insert conversation_summaries: %v", err)
	}

	_, err = db.Exec(`
		INSERT INTO conversations_fts VALUES ('c-active', 0);
		INSERT INTO conversations_fts VALUES ('c-archived', 1);
	`)
	if err != nil {
		t.Fatalf("insert conversations_fts: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close sqlite: %v", err)
	}

	client := antigravity.NewClient(agHome, cfgHome)
	scanner := NewScanner(client)

	items, err := scanner.ScanMetadata()
	if err != nil {
		t.Fatalf("ScanMetadata failed: %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("expected 2 worktrees (archived + orphan), got %d", len(items))
	}

	found := make(map[string]antigravity.ConversationStatus)
	for _, wt := range items {
		found[wt.Name] = wt.ConversationStatus
	}

	if _, ok := found["wt-active"]; ok {
		t.Errorf("expected wt-active to be excluded")
	}
	if found["wt-archived"] != antigravity.ConvStatusArchived {
		t.Errorf("expected wt-archived to have status Archived, got %q", found["wt-archived"])
	}
	if found["wt-orphan"] != antigravity.ConvStatusOrphaned {
		t.Errorf("expected wt-orphan to have status Orphaned, got %q", found["wt-orphan"])
	}
}

func TestScanMetadataFailsClosedWhenDBMissing(t *testing.T) {
	tmpDir := t.TempDir()
	agHome := filepath.Join(tmpDir, "antigravity")
	cfgHome := filepath.Join(tmpDir, "config")
	wtDir := filepath.Join(agHome, "worktrees", "demo", "wt-1")

	if err := os.MkdirAll(wtDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dotGit := filepath.Join(wtDir, ".git")
	if err := os.WriteFile(dotGit, []byte("gitdir: /nonexistent/.git/worktrees/x\n"), 0o644); err != nil {
		t.Fatalf("write .git: %v", err)
	}

	client := antigravity.NewClient(agHome, cfgHome)
	scanner := NewScanner(client)

	items, err := scanner.ScanMetadata()
	if err == nil {
		t.Fatalf("expected error when conversation_summaries.db is missing, got nil and %d items", len(items))
	}
	if len(items) != 0 {
		t.Errorf("expected 0 items on DB error, got %d", len(items))
	}
}
