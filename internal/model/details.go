package model

// ContainerDetails is an allowlist. Environment variables, commands and labels
// often carry secrets, so they are never read into this structure.
type ContainerDetails struct {
	Name             string    `json:"name"`
	Image            string    `json:"image"`
	Kind             string    `json:"kind,omitempty"`
	Protected        bool      `json:"protected"`
	CreatedAt        string    `json:"createdAt"`
	Status           string    `json:"status"`
	Health           string    `json:"health,omitempty"`
	RestartPolicy    string    `json:"restartPolicy"`
	StopTimeout      *int      `json:"stopTimeout"`
	Privileged       bool      `json:"privileged"`
	DockerSocket     bool      `json:"dockerSocket"`
	Mounts           []Mount   `json:"mounts"`
	Networks         []Network `json:"networks"`
	Project          string    `json:"project,omitempty"`
	Service          string    `json:"service,omitempty"`
	ComposeFiles     []string  `json:"composeFiles"`
	ComposeDirectory string    `json:"composeDirectory,omitempty"`
}
type Mount struct {
	Type        string `json:"type"`
	Name        string `json:"name,omitempty"`
	Source      string `json:"source"`
	Destination string `json:"destination"`
	ReadOnly    bool   `json:"readOnly"`
	Anonymous   bool   `json:"anonymous"`
}
type Network struct {
	Name string `json:"name"`
	IP   string `json:"ip,omitempty"`
}
