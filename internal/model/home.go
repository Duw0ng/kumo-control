package model

import "time"

const (
	JobHome     = "home"         // put Kumo itself in a server
	HomeProject = "kumo-control" // its project there, in ~/kumo

	HomePrivate = "private" // only through a tunnel from another Kumo
	HomeDomain  = "domain"  // on the Internet, with HTTPS
)

// Home is the Kumo that lives in a server, as this one remembers it.
type Home struct {
	Server  string    `json:"server"`
	Name    string    `json:"name"`
	Mode    string    `json:"mode"`
	Host    string    `json:"host,omitempty"` // domain
	Port    int       `json:"port"`           // in the server, on 127.0.0.1
	Version string    `json:"version"`
	At      time.Time `json:"at"`
	Away    bool      `json:"away"` // that one does the work and this one rests
}

// HomePlan is what there is in a server before installing or updating.
type HomePlan struct {
	Arch      string     `json:"arch"`
	Installed *Home      `json:"installed"` // null: there is none
	Port      int        `json:"port"`
	Free      int64      `json:"free"`
	Memory    int64      `json:"memory"`
	Proxy     bool       `json:"proxy"` // ready for a domain
	Problems  []MoveNote `json:"problems"`
	Notes     []MoveNote `json:"notes"`
	// Administrators of the one installed there without a second factor, by
	// name; "?" when it could not be asked.
	Factor string `json:"-"`
}

// HomeFiles is what the server needs to run Kumo.
type HomeFiles struct {
	Binary   string            // path of the program for its processor
	Web      string            // folder of the panel
	Settings map[string]string // secrets, only for a new installation
	Aliases  []string          // addresses by which Kumo knows that server
}
