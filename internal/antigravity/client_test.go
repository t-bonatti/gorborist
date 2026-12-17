package antigravity

import (
	"database/sql"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestCleanFileURI(t *testing.T) {
	cases := []struct {
		input    string
		expected string
	}{
		{input: "file:///Users/user/project", expected: filepath.Clean("/Users/user/project")},
		{input: "/Users/user/project", expected: filepath.Clean("/Users/user/project")},
		{input: "file:///Users/user/project/", expected: filepath.Clean("/Users/user/project")},
		{input: "file:///Users/my%20user/project", expected: filepath.Clean("/Users/my user/project")},
		{input: "file:///C:/Users/user/project", expected: filepath.Clean("C:/Users/user/project")},
		{input: "file:///c%3A/Users/user/project", expected: filepath.Clean("c:/Users/user/project")},
	}

	for _, c := range cases {
		got := cleanFileURI(c.input)
		if got != c.expected {
			t.Errorf("cleanFileURI(%q) = %q; want %q", c.input, got, c.expected)
		}
	}
}

func sqliteTestDSN(dbPath string) string {
	uriPath := filepath.ToSlash(dbPath)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	return (&url.URL{Scheme: "file", Path: uriPath}).String()
}

func TestLoadConversationsMock(t *testing.T) {
	tmpDir := t.TempDir()
	dbPath := filepath.Join(tmpDir, "conversation_summaries.db")

	db, err := sql.Open("sqlite", sqliteTestDSN(dbPath))
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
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
		INSERT INTO conversation_summaries VALUES (
			'c-123', 'Feature Auth', 'Summary...', 'CASCADE_RUN_STATUS_RUNNING',
			'p-456', '["file:///Users/test/wt-1"]', 0, '2026-10-24 12:00:00'
		);
		INSERT INTO conversation_summaries VALUES (
			'c-789', 'Bugfix DB', 'Summary...', 'CASCADE_RUN_STATUS_IDLE',
			'p-456', '["file:///Users/test/wt-2"]', 0, '2026-10-24 11:00:00'
		);
		INSERT INTO conversation_summaries VALUES (
			'c-999', 'Old Task', 'Summary...', 'CASCADE_RUN_STATUS_IDLE',
			'p-456', '["file:///Users/test/wt-3"]', 0, '2026-10-24 10:00:00'
		);
		INSERT INTO conversations_fts VALUES ('c-123', 0);
		INSERT INTO conversations_fts VALUES ('c-789', 0);
		INSERT INTO conversations_fts VALUES ('c-999', 1);
	`)
	if err != nil {
		t.Fatalf("failed to init db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("failed to close db: %v", err)
	}

	client := NewClient(tmpDir, tmpDir)
	projects := map[string]*ProjectInfo{
		"p-456": {
			ID:     "p-456",
			Name:   "MyProject",
			Status: ProjectStatusInactive,
		},
	}

	convs, err := client.LoadConversations(projects)
	if err != nil {
		t.Fatalf("LoadConversations failed: %v", err)
	}

	// Verify c-123 is Active
	conv1, ok := convs[filepath.Clean("/Users/test/wt-1")]
	if !ok {
		t.Fatalf("missing wt-1 in convs")
	}
	if conv1.Status != ConvStatusActive {
		t.Errorf("expected ConvStatusActive, got %v", conv1.Status)
	}
	if conv1.Title != "Feature Auth" {
		t.Errorf("expected 'Feature Auth', got %q", conv1.Title)
	}

	// Verify c-789 (non-archived) is Active
	conv2, ok := convs[filepath.Clean("/Users/test/wt-2")]
	if !ok {
		t.Fatalf("missing wt-2 in convs")
	}
	if conv2.Status != ConvStatusActive {
		t.Errorf("expected ConvStatusActive, got %v", conv2.Status)
	}

	// Verify c-999 is Archived
	conv3, ok := convs[filepath.Clean("/Users/test/wt-3")]
	if !ok {
		t.Fatalf("missing wt-3 in convs")
	}
	if conv3.Status != ConvStatusArchived {
		t.Errorf("expected ConvStatusArchived, got %v", conv3.Status)
	}

	// Verify ProjectStatus was upgraded to Active because c-123 is running
	if projects["p-456"].Status != ProjectStatusActive {
		t.Errorf("expected ProjectStatusActive, got %v", projects["p-456"].Status)
	}
}

func TestLoadConversationsPathWithSpecialChars(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "dir#special name")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	dbPath := filepath.Join(dir, "conversation_summaries.db")

	db, err := sql.Open("sqlite", sqliteTestDSN(dbPath))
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
		INSERT INTO conversation_summaries VALUES (
			'c-1', 'Special Path', '', 'CASCADE_RUN_STATUS_IDLE',
			'p-1', '["file:///Users/test/wt"]', 0, '2026-10-24 12:00:00'
		);
	`)
	if err != nil {
		t.Fatalf("init db: %v", err)
	}
	if err := db.Close(); err != nil {
		t.Fatalf("close db: %v", err)
	}

	client := NewClient(dir, dir)
	convs, err := client.LoadConversations(map[string]*ProjectInfo{})
	if err != nil {
		t.Fatalf("LoadConversations failed on path with special chars: %v", err)
	}
	if _, ok := convs[filepath.Clean("/Users/test/wt")]; !ok {
		t.Errorf("expected /Users/test/wt in convs")
	}
}
