package model

const JobMove = "move" // carry a project to another server

// MoveNote is a reason not to move a project, or something to know first.
type MoveNote struct {
	Code   string `json:"code"`
	Detail string `json:"detail,omitempty"`
}

// MovePlan is what moving a project would do. With problems it is not done.
type MovePlan struct {
	Project  string     `json:"project"`
	Folder   string     `json:"folder"`
	Services []string   `json:"services"`
	Running  []string   `json:"running"` // services that will stop meanwhile
	Volumes  []string   `json:"volumes"`
	Ports    []string   `json:"ports"`
	Bytes    int64      `json:"bytes"` // about what crosses Kumo, before compressing
	Free     int64      `json:"free"`
	Problems []MoveNote `json:"problems"`
	Notes    []MoveNote `json:"notes"`
}

// How a move ended.
const (
	MoveDone    = "moved"         // runs in the new server; the original is stopped
	MoveCopied  = "copied"        // runs in both
	MoveRefused = "move_problem"  // nothing was touched
	MoveUndone  = "move_undone"   // the original runs again, the copy was removed
	MoveLeft    = "move_left"     // the original runs again, remains were left in the other
	MoveStopped = "move_stopped"  // the original could not be started again
	MoveBoth    = "move_original" // the copy works, but the original did not answer at the end
)
