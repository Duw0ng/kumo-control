package model

// ProjectContainer is what planning an action on a Compose project needs.
type ProjectContainer struct {
	ID    string
	State ContainerState
	// Service and its dependencies: service name to Compose condition.
	Service   string
	DependsOn map[string]string
	OneOff    bool // created by `docker compose run`
	Source    ComposeSource
}

type ProjectStep struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Service     string `json:"service"`
	State       string `json:"state"`
	Kind        string `json:"kind,omitempty"`
	Protected   bool   `json:"protected"`
	StopTimeout *int   `json:"stopTimeout"`
	// WaitHealthy: a later step needs this container to pass its health check.
	WaitHealthy bool `json:"waitHealthy"`
}

type SkippedContainer struct {
	Name   string `json:"name"`
	State  string `json:"state"`
	Reason string `json:"reason"`
}

// ProjectPlan lists the steps in the order Kumo will send them.
type ProjectPlan struct {
	Project string             `json:"project"`
	Action  string             `json:"action"`
	Steps   []ProjectStep      `json:"steps"`
	Skipped []SkippedContainer `json:"skipped"`
}
