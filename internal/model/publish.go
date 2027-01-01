package model

import "time"

const (
	ProxyNone  = "none"
	ProxyCaddy = "caddy"
	ProxyNginx = "nginx"
	ProxyOther = "other"

	ProxyProject = "kumo-proxy" // the one Kumo offers when there is none
)

// Proxy is the program that answers on ports 80 and 443 of a server.
type Proxy struct {
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`                // container or system service
	Container bool     `json:"container"`           // false: installed on the system
	Own       bool     `json:"own"`                 // installed by Kumo
	Config    string   `json:"config"`              // file Kumo would change, on the server
	Ready     bool     `json:"ready"`               // Kumo can publish with it
	Reason    string   `json:"reason,omitempty"`    // why not
	Privilege bool     `json:"privilege"`           // needs sudo
	HTTPS     bool     `json:"https"`               // can obtain certificates
	Sites     []Site   `json:"sites"`               // published by Kumo
	Others    []string `json:"others"`              // names already configured by others
	Installed bool     `json:"installed,omitempty"` // ~/kumo/kumo-proxy exists
}

type Site struct {
	Host   string `json:"host"`
	Target string `json:"target"`
	TLS    bool   `json:"tls"`
	// Redirect is the other name where this one sends its visits.
	Redirect string `json:"redirect,omitempty"`
}

// SiteRequest publishes a container's port, or a port of the server.
type SiteRequest struct {
	Host      string `json:"host"`
	Container string `json:"container"`
	Port      int    `json:"port"`
	TLS       bool   `json:"tls"`      // the program itself speaks HTTPS
	Redirect  string `json:"redirect"` // instead of a program: a name already published
}

type SiteResult struct {
	Upstream  string `json:"upstream"`
	Reachable *bool  `json:"reachable"` // from the proxy; null: not tested
	HTTPS     string `json:"https"`     // automatic, ok, unavailable, failed
	Detail    string `json:"detail,omitempty"`
}

type SiteCheck struct {
	Addresses []string   `json:"addresses"`
	OK        bool       `json:"ok"`
	Status    int        `json:"status"`
	Error     string     `json:"error,omitempty"`
	Expires   *time.Time `json:"expires,omitempty"`
}

// ComposeVersion is a copy, kept on the server, of files that were applied.
type ComposeVersion struct {
	ID      string   `json:"id"`
	At      string   `json:"at"`
	Current bool     `json:"current"` // equal to the files as they are now
	Changed []string `json:"changed"` // files that differ from now
}
type VersionFile struct {
	Path   string `json:"path"`
	Hidden bool   `json:"hidden"` // may hold passwords
	Then   string `json:"then"`
	Now    string `json:"now"`
}
