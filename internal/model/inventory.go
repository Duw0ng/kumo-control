package model

import "time"

// Inventory describes what Docker keeps on disk and who refers to it. UsedBy
// holds container names, running or not. An empty list means no container
// refers to it now, not that it is safe to delete.
type Inventory struct {
	Images   []Image       `json:"images"`
	Volumes  []Volume      `json:"volumes"`
	Networks []NetworkInfo `json:"networks"`
}
type Image struct {
	ID        string    `json:"id"`
	Tags      []string  `json:"tags"`
	Size      int64     `json:"size"`
	CreatedAt time.Time `json:"createdAt"`
	UsedBy    []string  `json:"usedBy"`
}
type Volume struct {
	Name      string   `json:"name"`
	Driver    string   `json:"driver"`
	Project   string   `json:"project,omitempty"`
	Anonymous bool     `json:"anonymous"`
	CreatedAt string   `json:"createdAt,omitempty"`
	UsedBy    []string `json:"usedBy"`
}
type NetworkInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Driver   string   `json:"driver"`
	Internal bool     `json:"internal"`
	BuiltIn  bool     `json:"builtIn"`
	Project  string   `json:"project,omitempty"`
	UsedBy   []string `json:"usedBy"`
}
