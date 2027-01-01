package model

// ContainerUsage is one live sample of a running container.
type ContainerUsage struct {
	ID string `json:"id"`
	// CPU is the share of the whole server, 0 to 100. Null until two samples
	// exist, because Docker only reports accumulated time.
	CPU    *float64 `json:"cpu"`
	Memory uint64   `json:"memory"` // bytes, without reclaimable file cache
	Limit  uint64   `json:"limit"`  // bytes; the server's memory when unlimited
}

// LiveSample is one round of live usage. Containers is null when Docker is not
// available; the server's own numbers still arrive.
type LiveSample struct {
	Metrics    Metrics          `json:"metrics"`
	Containers []ContainerUsage `json:"containers"`
	// Every container, running or not. Used by monitoring only.
	States []ContainerBrief `json:"-"`
}
