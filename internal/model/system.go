package model

import "time"

// System is a read-only look at the server outside Docker. A nil list means
// the server could not tell, which is different from an empty one.
type System struct {
	Services  []SystemService `json:"services"`
	Ports     []ListeningPort `json:"ports"`
	Processes []Process       `json:"processes"`
	Updates   *Updates        `json:"updates"`
}
type SystemService struct {
	Name        string `json:"name"`
	State       string `json:"state"` // systemd: active, inactive, failed…
	Detail      string `json:"detail"`
	Description string `json:"description"`
}

const (
	ScopeAll      = "all"      // every interface
	ScopeLocal    = "local"    // only the server itself
	ScopeSpecific = "specific" // one address
)

type ListeningPort struct {
	Protocol  string   `json:"protocol"`
	Port      int      `json:"port"`
	Scope     string   `json:"scope"`
	Addresses []string `json:"addresses"`
	Process   string   `json:"process,omitempty"` // Linux shows only the SSH user's own
}
type Process struct {
	PID     int     `json:"pid"`
	User    string  `json:"user"`
	CPU     float64 `json:"cpu"` // average since the process started, % of one core
	Memory  int64   `json:"memory"`
	Seconds int64   `json:"seconds"`
	Name    string  `json:"name"` // never the arguments: they can hold passwords
}
type Updates struct {
	Total          int        `json:"total"`
	Security       int        `json:"security"`
	Packages       []Package  `json:"packages"` // a first part of the list
	CheckedAt      *time.Time `json:"checkedAt"`
	RebootRequired bool       `json:"rebootRequired"`
}
type Package struct {
	Name     string `json:"name"`
	From     string `json:"from"`
	To       string `json:"to"`
	Security bool   `json:"security"`
}

// ServiceDetail is one service with the end of its log.
type ServiceDetail struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	State       string   `json:"state"`
	Detail      string   `json:"detail"`
	Result      string   `json:"result,omitempty"` // why it failed
	Boot        string   `json:"boot"`             // enabled, disabled, static…
	Log         []string `json:"log"`
	Core        bool     `json:"core"`           // cannot be stopped from Kumo
	Fixed       bool     `json:"fixed"`          // nor restarted
	Done        bool     `json:"done"`           // the action ended well
	Slow        bool     `json:"slow,omitempty"` // still working after 20 s
}
