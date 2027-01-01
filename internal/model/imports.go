package model

import "strings"

const (
	JobClone   = "clone"   // git clone into a new folder
	JobRebuild = "rebuild" // up -d --build
	JobUpdate  = "update"  // download from Git, then rebuild
	JobDown    = "down"    // remove the containers, keep files and volumes
)

// ComposeTarget names a project. File, relative to Kumo's folder for imported
// projects, is only used while the project has no containers.
type ComposeTarget struct {
	Project string
	File    string
	// For updates from Git: another branch, or a commit already downloaded.
	Branch, Commit string
	From           string // test copy that has that commit
	Auto           bool   // started by Kumo
	// For updates from an archive: the one received, or the last one to take back.
	Upload, Back string
	Name         string // of the archive
}

// Imported is a project folder in ~/kumo of the SSH user.
type Imported struct {
	Name    string          `json:"name"`
	Dir     string          `json:"dir"`
	Kind    string          `json:"kind"`    // compose, dockerfile, node, python, go, php, static, unknown
	Compose []string        `json:"compose"` // candidates, relative
	Git     string          `json:"git,omitempty"`
	Branch  string          `json:"branch,omitempty"`
	Commit  string          `json:"commit,omitempty"`
	Env     []string        `json:"env"`     // example files with variables to fill in
	Propose []GeneratedFile `json:"propose"` // files Kumo would add
	Notes   []string        `json:"notes"`
}
type GeneratedFile struct {
	Name string `json:"name"`
	Text string `json:"text"`
}

// ComposeRisk is something in the files worth knowing before running them.
type ComposeRisk struct {
	Service string `json:"service"`
	Code    string `json:"code"`
	Detail  string `json:"detail,omitempty"`
}

// ComposeSets tells whether an action starts containers from the files.
func ComposeSets(action string) bool {
	return action == JobApply || action == JobRebuild || action == JobUpdate || action == JobRelease
}

func ValidComposeFile(f string) bool {
	return f != "" && len(f) < 500 && !strings.HasPrefix(f, "/") && !strings.ContainsAny(f, "\x00\r\n") &&
		!strings.Contains("/"+f+"/", "/../") && !strings.HasPrefix(f, "-")
}
