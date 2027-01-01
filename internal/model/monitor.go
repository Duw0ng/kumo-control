package model

import "time"

// ContainerBrief is the state of one container in a live sample.
type ContainerBrief struct {
	ID, Name, State, Status string
}

// Point aggregates the samples of one interval. Null means no sample had it.
type Point struct {
	At      time.Time `json:"at"`
	CPU     *float64  `json:"cpu"`    // average share of the server, 0 to 100
	CPUMax  *float64  `json:"cpuMax"` // highest sample
	Memory  *float64  `json:"memory"` // average bytes
	Total   *float64  `json:"total,omitempty"`
	Disk    *float64  `json:"disk,omitempty"`
	DiskMax *float64  `json:"diskTotal,omitempty"`
	// Of the server only.
	Temperature *float64 `json:"temperature,omitempty"` // highest sample
	Received    *float64 `json:"received,omitempty"`    // average bytes per second
	Sent        *float64 `json:"sent,omitempty"`
}
type History struct {
	Interval   int      `json:"interval"` // seconds per point
	Points     []Point  `json:"points"`
	Containers []string `json:"containers"`
}

const (
	AlertUnreachable = "server_unreachable"
	AlertDisk        = "disk_high"
	AlertMemory      = "memory_high"
	AlertCPU         = "cpu_high"
	AlertHot         = "temperature_high"
	AlertDown        = "container_down"
	AlertUnhealthy   = "container_unhealthy"
	AlertRestarting  = "container_restarting"
	AlertWeb         = "web_down"
	AlertCertificate = "certificate_expiring"
)

type Alert struct {
	ID       int64      `json:"id"`
	ServerID string     `json:"serverId,omitempty"`
	CheckID  string     `json:"checkId,omitempty"`
	Kind     string     `json:"kind"`
	Target   string     `json:"target,omitempty"`
	Value    string     `json:"value,omitempty"`
	OpenedAt time.Time  `json:"openedAt"`
	ClosedAt *time.Time `json:"closedAt"`
}

// WebCheck is an address Kumo requests from the machine where it runs.
type WebCheck struct {
	ID          string     `json:"id"`
	URL         string     `json:"url"`
	CheckedAt   *time.Time `json:"checkedAt"`
	OK          bool       `json:"ok"`
	Status      int        `json:"status,omitempty"`
	Millis      int        `json:"millis,omitempty"`
	Error       string     `json:"error,omitempty"`
	CertExpires *time.Time `json:"certExpires"`
	Failures    int        `json:"failures"`
}
