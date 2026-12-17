package antigravity

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Client handles interaction with Antigravity metadata on disk.
type Client struct {
	AntigravityHome string
	ConfigHome      string
}

// NewClient creates a new Antigravity client.
func NewClient(antigravityHome, configHome string) *Client {
	home, _ := os.UserHomeDir()
	if antigravityHome == "" {
		antigravityHome = filepath.Join(home, ".gemini", "antigravity")
		if env := os.Getenv("ANTIGRAVITY_HOME"); env != "" {
			antigravityHome = env
		}
	}
	if configHome == "" {
		configHome = filepath.Join(home, ".gemini", "config")
		if env := os.Getenv("ANTIGRAVITY_CONFIG_HOME"); env != "" {
			configHome = env
		}
	}

	return &Client{
		AntigravityHome: antigravityHome,
		ConfigHome:      configHome,
	}
}

// WorktreesRoot returns the base folder where Antigravity creates worktrees.
func (c *Client) WorktreesRoot() string {
	return filepath.Join(c.AntigravityHome, "worktrees")
}

// LoadProjects reads all project JSONs from ~/.gemini/config/projects/
func (c *Client) LoadProjects() (map[string]*ProjectInfo, error) {
	projectsDir := filepath.Join(c.ConfigHome, "projects")
	entries, err := os.ReadDir(projectsDir)
	if err != nil {
		return nil, fmt.Errorf("failed to read projects dir: %w", err)
	}

	projects := make(map[string]*ProjectInfo)

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		path := filepath.Join(projectsDir, entry.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}

		var raw struct {
			ID               string `json:"id"`
			Name             string `json:"name"`
			ProjectResources struct {
				Resources []struct {
					FolderURI string `json:"folderUri"`
					GitFolder struct {
						FolderURI string `json:"folderUri"`
					} `json:"gitFolder"`
				} `json:"resources"`
			} `json:"projectResources"`
			Environments struct {
				Environments []struct {
					ID        string `json:"id"`
					Name      string `json:"name"`
					Resources struct {
						Resources []struct {
							FolderURI string `json:"folderUri"`
						} `json:"resources"`
					} `json:"resources"`
				} `json:"environments"`
			} `json:"environments"`
		}

		if err := json.Unmarshal(data, &raw); err != nil {
			continue
		}

		if raw.ID == "" {
			raw.ID = strings.TrimSuffix(entry.Name(), ".json")
		}

		pInfo := &ProjectInfo{
			ID:     raw.ID,
			Name:   raw.Name,
			Status: ProjectStatusInactive, // default, will be refined with active detection
		}

		// Find main repo path
		for _, res := range raw.ProjectResources.Resources {
			uri := res.GitFolder.FolderURI
			if uri == "" {
				uri = res.FolderURI
			}
			if uri != "" {
				pInfo.MainRepoPath = cleanFileURI(uri)
				break
			}
		}

		// Environments
		for _, env := range raw.Environments.Environments {
			pInfo.Environments = append(pInfo.Environments, env.Name)
		}

		projects[pInfo.ID] = pInfo
		if pInfo.Name != "" {
			projects[pInfo.Name] = pInfo
		}
	}

	return projects, nil
}

// LoadConversations reads conversation summaries and maps workspace paths to conversation metadata.
func (c *Client) LoadConversations(projects map[string]*ProjectInfo) (map[string]*ConversationInfo, error) {
	dbPath := filepath.Join(c.AntigravityHome, "conversation_summaries.db")
	if _, err := os.Stat(dbPath); err != nil {
		return nil, fmt.Errorf("conversation_summaries.db not found: %w", err)
	}

	uriPath := filepath.ToSlash(dbPath)
	if !strings.HasPrefix(uriPath, "/") {
		uriPath = "/" + uriPath
	}
	dsn := (&url.URL{
		Scheme:   "file",
		Path:     uriPath,
		RawQuery: "mode=ro&_pragma=busy_timeout(5000)",
	}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open summaries db: %w", err)
	}
	defer db.Close()

	query := `
		SELECT cs.conversation_id, cs.title, cs.preview, cs.status, cs.project_id,
		       cs.workspace_uris, cs.not_fully_idle, cs.last_modified_time,
		       COALESCE(cf.archived, 0) as is_archived
		FROM conversation_summaries cs
		LEFT JOIN (SELECT conversation_id, max(archived) as archived FROM conversations_fts GROUP BY conversation_id) cf
		  ON cs.conversation_id = cf.conversation_id
	`

	rows, err := db.Query(query)
	if err != nil {
		return nil, fmt.Errorf("failed to query conversation_summaries: %w", err)
	}
	defer rows.Close()

	convByWorkspace := make(map[string]*ConversationInfo)

	for rows.Next() {
		var (
			cid, title, preview, status, pid, wUrisStr string
			notFullyIdle, isArchived                   int
			lastModTime                                time.Time
		)

		err := rows.Scan(
			&cid,
			&title,
			&preview,
			&status,
			&pid,
			&wUrisStr,
			&notFullyIdle,
			&lastModTime,
			&isArchived,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan conversation_summaries row: %w", err)
		}

		isRunning := status == "CASCADE_RUN_STATUS_RUNNING"
		isBusy := notFullyIdle == 1
		isCurrentlyActive := isRunning || isBusy

		convStatus := ConvStatusActive
		if isArchived == 1 && !isCurrentlyActive {
			convStatus = ConvStatusArchived
		}

		// Mark project as active if this conversation is active
		if isCurrentlyActive {
			if proj, ok := projects[pid]; ok {
				proj.Status = ProjectStatusActive
			}
		}

		var uris []string
		_ = json.Unmarshal([]byte(wUrisStr), &uris)

		projectName := ""
		if proj, ok := projects[pid]; ok {
			projectName = proj.Name
		}

		convInfo := &ConversationInfo{
			ID:            cid,
			Title:         title,
			Preview:       preview,
			Status:        convStatus,
			RawStatus:     status,
			ProjectID:     pid,
			ProjectName:   projectName,
			WorkspaceURIs: uris,
			LastModified:  lastModTime,
			NotFullyIdle:  notFullyIdle == 1,
		}

		for _, uri := range uris {
			cleanPath := cleanFileURI(uri)
			convByWorkspace[cleanPath] = convInfo
			// Also support case where uri doesn't have file://
			convByWorkspace[filepath.Clean(uri)] = convInfo
		}
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating conversation_summaries rows: %w", err)
	}

	return convByWorkspace, nil
}

func cleanFileURI(uri string) string {
	if strings.HasPrefix(uri, "file://") {
		if parsed, err := url.Parse(uri); err == nil {
			p := parsed.Path
			// On Windows, file:///C:/foo parses to "/C:/foo"; strip the leading slash.
			if len(p) >= 3 && p[0] == '/' && isASCIIAlpha(p[1]) && p[2] == ':' {
				p = p[1:]
			}
			return filepath.Clean(p)
		}
	}
	return filepath.Clean(strings.TrimPrefix(uri, "file://"))
}

func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}
