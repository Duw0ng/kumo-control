package model

import (
	"regexp"
	"time"
)

const (
	JobRelease  = "release"       // go back to an earlier commit, then rebuild
	AlertDeploy = "deploy_failed" // an automatic update did not work
)

var commitID = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func ValidCommit(c string) bool { return commitID.MatchString(c) }

type GitCommit struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	At      string `json:"at,omitempty"`
}

// GitStatus compares the project folder with its repository.
type GitStatus struct {
	URL      string      `json:"url"`
	Branch   string      `json:"branch"`
	Head     GitCommit   `json:"head"`
	Latest   string      `json:"latest"` // commit of the branch in the repository
	Branches []string    `json:"branches"`
	Edited   []string    `json:"edited"` // tracked files changed on the server
	Log      []GitCommit `json:"log"`
	Problem  string      `json:"problem,omitempty"` // the repository's own error
	Private  bool        `json:"private"`           // read with a key made by Kumo
	CopyOf   string      `json:"copyOf,omitempty"`  // this is a test copy of that project
	Copies   []GitCopy   `json:"copies"`
}

// GitCopy is a test copy of a project and the version it has.
type GitCopy struct {
	Name string    `json:"name"`
	Head GitCommit `json:"head"`
}

// ProjectCopy is what making a test copy left.
type ProjectCopy struct {
	Name  string     `json:"name"`
	File  string     `json:"file"`
	Ports []CopyPort `json:"ports"`
}
type CopyPort struct {
	Service string `json:"service"`
	From    int    `json:"from"`
	To      int    `json:"to"`
}

// GitMove is what changing the project folder to another commit did.
type GitMove struct {
	From, To GitCommit
	Code     int
}

// Results of a deployment.
const (
	DeployOK         = "ok"
	DeployReview     = "review"          // downloaded, not started: it asks for new permissions
	DeployFailed     = "failed"          // the new version stayed in place
	DeployRolledBack = "rolled_back"     // the previous version is running again
	DeployStuck      = "rollback_failed" // neither version could be confirmed
	DeployUnknown    = "unknown"
)

type Deployment struct {
	ID       string    `json:"id"` // of its job
	ServerID string    `json:"-"`
	Project  string    `json:"-"`
	From     string    `json:"from"`
	To       string    `json:"to"`
	Subject  string    `json:"subject"`
	Auto     bool      `json:"auto"`
	Result   string    `json:"result"`
	Detail   string    `json:"detail"`
	At       time.Time `json:"at"`
}

// GitWatch is a project that Kumo updates by itself.
type GitWatch struct {
	ServerID  string     `json:"-"`
	Project   string     `json:"-"`
	NextAt    time.Time  `json:"-"`
	CheckedAt *time.Time `json:"checkedAt"`
	Failed    string     `json:"failed,omitempty"` // commit that did not work; not tried again
	Error     string     `json:"error,omitempty"`
	Failures  int        `json:"failures"` // checks in a row without an answer
	Hook      string     `json:"-"`        // public part of its webhook address
	Hooked    bool       `json:"hooked"`
}
