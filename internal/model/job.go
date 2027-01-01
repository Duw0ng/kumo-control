package model

import "time"

// Job records an explicitly authorized, durable Docker action.
// No credentials or remote command output are stored with a job.
type Job struct {
	ID                         string `json:"id"`
	ServerID                   string `json:"serverId"`
	ContainerID                string `json:"containerId"`
	ContainerName              string `json:"containerName,omitempty"`
	DefaultTimeoutAcknowledged bool   `json:"defaultTimeoutAcknowledged"`
	ErrorCode                  string `json:"errorCode,omitempty"`
	ErrorMessage               string `json:"errorMessage,omitempty"`
	Action                     string `json:"action"`
	// ConfirmName is what the administrator typed. It is only needed until
	// dispatch, so it is neither stored nor returned.
	ConfirmName   string    `json:"-"`
	Status        string    `json:"status"`
	Detail        string    `json:"detail,omitempty"`
	ObservedState string    `json:"observedState,omitempty"`
	CreatedAt     time.Time `json:"createdAt"`
	UpdatedAt     time.Time `json:"updatedAt"`
	// Set when the job is one step of an action on a whole project.
	Batch   string `json:"batch,omitempty"`
	Project string `json:"project,omitempty"`
	Step    int    `json:"step,omitempty"`
	Steps   int    `json:"steps,omitempty"`
	Actor   string `json:"actor,omitempty"`
	Auto    bool   `json:"auto,omitempty"` // started by Kumo, not by the administrator
}

const (
	JobPending   = "pending" // a later step of a project, not sent yet
	JobQueued    = "queued"
	JobRunning   = "running"
	JobVerifying = "verifying"
	JobSucceeded = "succeeded"
	JobFailed    = "failed"
	JobUnknown   = "unknown"
)

func (j Job) Active() bool {
	return j.Status == JobPending || j.Status == JobQueued || j.Status == JobRunning || j.Status == JobVerifying
}

// Job details for a stop that Docker completed but that was not clean.
const (
	DetailForced = "stopped_forced" // exit 137: SIGKILL, usually after StopTimeout
	DetailOOM    = "stopped_oom"
)

type ContainerState struct {
	Name        string `json:"name"`
	Image       string `json:"image"`
	Kind        string `json:"kind,omitempty"`
	Protected   bool   `json:"protected"`
	StopTimeout *int   `json:"stopTimeout"`
	Status      string `json:"status"`
	Running     bool   `json:"running"`
	Paused      bool   `json:"paused"`
	Restarting  bool   `json:"restarting"`
	StartedAt   string `json:"startedAt"`
	ExitCode    int    `json:"exitCode"`
	OOMKilled   bool   `json:"oomKilled"`
	Health      string `json:"health,omitempty"`
}
