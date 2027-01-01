package model

// DatabaseStatus describes a database server without reading what it stores.
type DatabaseStatus struct {
	Engine      string          `json:"engine"`
	Version     string          `json:"version"`
	Uptime      int64           `json:"uptime"` // seconds
	Connections int64           `json:"connections"`
	Limit       int64           `json:"limit"`            // of connections
	Memory      int64           `json:"memory,omitempty"` // Redis
	Persistent  bool            `json:"persistent"`       // Redis: something reaches the disk
	Databases   []DatabaseEntry `json:"databases"`
	Users       []DatabaseUser  `json:"users"`
}
type DatabaseEntry struct {
	Name        string `json:"name"`
	Size        *int64 `json:"size,omitempty"`
	Owner       string `json:"owner,omitempty"`
	Connections int64  `json:"connections,omitempty"`
	Keys        *int64 `json:"keys,omitempty"` // Redis
}
type DatabaseUser struct {
	Name  string `json:"name"`
	Host  string `json:"host,omitempty"` // MySQL: from where
	Admin bool   `json:"admin"`
	Login bool   `json:"login"`
}
