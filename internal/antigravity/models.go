package antigravity

import (
	"time"
)

// ProjectStatus represents the state of a project in Antigravity.
type ProjectStatus string

const (
	ProjectStatusActive   ProjectStatus = "Active"   // Currently open / active in Antigravity
	ProjectStatusInactive ProjectStatus = "Inactive" // Registered in Antigravity, but idle
	ProjectStatusDeleted  ProjectStatus = "Deleted"  // No longer registered / deleted in Antigravity
	ProjectStatusUnknown  ProjectStatus = "Unknown"  // Unknown or legacy status
)

// ConversationStatus represents the state of a conversation in Antigravity.
type ConversationStatus string

const (
	ConvStatusActive   ConversationStatus = "Active"   // Exists in Antigravity (not archived)
	ConvStatusArchived ConversationStatus = "Archived" // Archived in Antigravity
	ConvStatusOrphaned ConversationStatus = "Orphaned" // Deleted from Antigravity
)

// ProjectInfo contains information about an Antigravity project.
type ProjectInfo struct {
	ID           string
	Name         string
	MainRepoPath string
	Status       ProjectStatus
	Environments []string
}

// ConversationInfo contains information about an Antigravity conversation.
type ConversationInfo struct {
	ID            string
	Title         string
	Preview       string
	Status        ConversationStatus
	RawStatus     string
	ProjectID     string
	ProjectName   string
	WorkspaceURIs []string
	LastModified  time.Time
	NotFullyIdle  bool
}
