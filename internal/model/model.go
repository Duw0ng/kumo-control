package model

import "time"

type Server struct {
	ID           string    `json:"id"`
	Name         string    `json:"name"`
	Host         string    `json:"host"`
	Port         int       `json:"port"`
	Username     string    `json:"username"`
	Fingerprint  string    `json:"fingerprint"`
	Control      bool      `json:"control"`
	Terminal     bool      `json:"terminal"`
	Monitor      bool      `json:"monitor"`
	Backup       bool      `json:"backup"`
	Level        string    `json:"level,omitempty"` // of the account that asks
	CreatedAt    time.Time `json:"createdAt"`
	EncryptedKey []byte    `json:"-"`
}
type Registration struct {
	Name        string `json:"name"`
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Fingerprint string `json:"fingerprint"`
	PrivateKey  string `json:"privateKey"`
	Control     bool   `json:"control"`
}
type Usage struct {
	Used  uint64 `json:"used"`
	Total uint64 `json:"total"`
}

// Traffic of the network cards, not of the internal networks of Docker.
type Traffic struct {
	Received float64 `json:"received"` // bytes per second
	Sent     float64 `json:"sent"`

	In, Out, At float64 `json:"-"` // counters, to compare with the next sample
}

// Since compares two readings. Counters that went back give nothing.
func (t *Traffic) Since(before *Traffic) *Traffic {
	if t == nil || before == nil || t.At-before.At < 0.05 || t.In < before.In || t.Out < before.Out {
		return nil
	}
	span := t.At - before.At
	return &Traffic{Received: (t.In - before.In) / span, Sent: (t.Out - before.Out) / span, In: t.In, Out: t.Out, At: t.At}
}

type Metrics struct {
	Hostname string   `json:"hostname"`
	OS       string   `json:"os"`
	CPU      *float64 `json:"cpu"`
	Cores    int      `json:"cores"`
	Memory   *Usage   `json:"memory"`
	Disk     *Usage   `json:"disk"`
	Uptime   *float64 `json:"uptime"`
	// Hottest sensor of the processor, in °C. Virtual machines have none.
	Temperature *float64    `json:"temperature"`
	Network     *Traffic    `json:"network"`
	SampledAt   time.Time   `json:"sampledAt"`
	Tasks       []TaskState `json:"-"` // nil: not asked. Used by monitoring only
}
type Container struct {
	ID           string      `json:"id"`
	Name         string      `json:"name"`
	Image        string      `json:"image"`
	State        string      `json:"state"`
	Status       string      `json:"status"`
	Ports        []string    `json:"ports"`
	PortBindings []PortRange `json:"portBindings"`
	// Compose ownership, empty for containers created outside Compose.
	Project string `json:"project,omitempty"`
	Service string `json:"service,omitempty"`
	// Filled by the API from the image name and the stored choices.
	Kind      string `json:"kind,omitempty"`
	Engine    string `json:"engine,omitempty"` // databases Kumo can back up
	Protected bool   `json:"protected"`
}
type Snapshot struct {
	Metrics         Metrics     `json:"metrics"`
	DockerAvailable bool        `json:"dockerAvailable"`
	DockerVersion   string      `json:"dockerVersion,omitempty"`
	DockerError     string      `json:"dockerError,omitempty"`
	DockerErrorCode string      `json:"dockerErrorCode,omitempty"`
	Containers      []Container `json:"containers"`
}
type Audit struct {
	ID       int64     `json:"id"`
	At       time.Time `json:"at"`
	Actor    string    `json:"actor"`
	SourceIP string    `json:"sourceIp,omitempty"`
	Action   string    `json:"action"`
	ServerID string    `json:"serverId"`
	Target   string    `json:"target"`
	Result   string    `json:"result"`
}

// PortRange preserves the host binding addresses separately from the ports.
// A zero public start means the port is exposed in the container only.
type PortRange struct {
	Protocol      string   `json:"protocol"`
	PrivateStart  int      `json:"privateStart"`
	PrivateEnd    int      `json:"privateEnd"`
	PublicStart   int      `json:"publicStart"`
	PublicEnd     int      `json:"publicEnd"`
	Addresses     []string `json:"addresses"`
	AllInterfaces bool     `json:"allInterfaces"`
}
