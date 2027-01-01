package model

const (
	JobApply = "apply" // docker compose up -d
	JobPull  = "pull"  // docker compose pull
)

// ComposeJob tells an action on a whole project from one on a container.
func ComposeJob(action string) bool {
	return ComposeSets(action) || action == JobPull || action == JobDown || action == JobClone || action == JobMove || action == JobHome
}

// ComposeSource is where Compose read the project, from its container labels.
type ComposeSource struct {
	Dir      string   `json:"dir"`
	Files    []string `json:"files"`
	EnvFiles []string `json:"envFiles"`
}

const (
	ComposeCreate   = "create"
	ComposeRecreate = "recreate"
	ComposeStart    = "start"
	ComposeSame     = "same"
	ComposeOrphan   = "orphan" // not in the files any more; Kumo leaves it alone
)

type ComposeChange struct {
	Name        string `json:"name"`
	Service     string `json:"service,omitempty"`
	Change      string `json:"change"`
	State       string `json:"state,omitempty"`
	Protected   bool   `json:"protected"`
	StopTimeout *int   `json:"stopTimeout"`
}

// WarningKept precedes the name of a volume or network whose settings differ
// from the files. Kumo never lets Compose replace it: that deletes the data.
const WarningKept = "kept:"

// ComposePlan is what `docker compose up -d` would do now.
type ComposePlan struct {
	Project  string          `json:"project"`
	Source   ComposeSource   `json:"source"`
	Changes  []ComposeChange `json:"changes"`
	Warnings []string        `json:"warnings"`
	Problem  string          `json:"problem,omitempty"` // Compose's own error text
	Revision string          `json:"revision"`
	Risks    []ComposeRisk   `json:"risks"`
	Reviewed bool            `json:"reviewed"` // false: the risks could not be read
	Builds   bool            `json:"builds"`   // some image is built here
	Imported bool            `json:"imported"` // lives in ~/kumo
	Git      bool            `json:"git"`
	// What the files ask for. Values are never read, only whether there is one.
	Variables      []ComposeVariable `json:"variables"`
	Profiles       []string          `json:"profiles"`
	ActiveProfiles []string          `json:"activeProfiles"`
}

const (
	VariableSet     = "set"
	VariableEmpty   = "empty"
	VariableDefault = "default"
	VariableMissing = "missing"
)

type ComposeVariable struct {
	Name     string `json:"name"`
	State    string `json:"state"`
	Required bool   `json:"required"`
	Default  string `json:"default,omitempty"`
}

func (p ComposePlan) Pending() bool {
	for _, c := range p.Changes {
		if c.Change == ComposeCreate || c.Change == ComposeRecreate || c.Change == ComposeStart {
			return true
		}
	}
	return false
}
