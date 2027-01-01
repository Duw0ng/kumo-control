package model

import "time"

type FileEntry struct {
	Name      string    `json:"name"`
	Type      string    `json:"type"` // file, dir, link or other
	Size      int64     `json:"size"`
	Mode      string    `json:"mode"`
	ChangedAt time.Time `json:"changedAt"`
	// For links: where it points, and whether that is a folder.
	Target    string `json:"target,omitempty"`
	Folder    bool   `json:"folder,omitempty"`
	Sensitive bool   `json:"sensitive,omitempty"`
}
type FileList struct {
	Path      string      `json:"path"`
	Entries   []FileEntry `json:"entries"`
	Truncated bool        `json:"truncated"`
}

// FileText is a small text file. Revision identifies the exact content, so a
// save can refuse to overwrite changes made meanwhile.
type FileText struct {
	Path      string    `json:"path"`
	Text      string    `json:"text"`
	Revision  string    `json:"revision"`
	Size      int64     `json:"size"`
	ChangedAt time.Time `json:"changedAt"`
}
