package model

import "regexp"

// ResourceChange creates or removes one thing Docker keeps.
type ResourceChange struct {
	Kind      string `json:"kind"`   // image, volume, network, container
	Action    string `json:"action"` // create, remove, connect, disconnect
	ID        string `json:"id"`     // of an image, network or container; name of a volume
	Name      string `json:"name"`   // when creating
	Container string `json:"container"`
	Internal  bool   `json:"internal"` // a network without a way out
}

var (
	resourceName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	resourceID   = regexp.MustCompile(`^(sha256:)?[a-f0-9]{64}$`)
)

func (c ResourceChange) Valid() bool {
	switch c.Kind + " " + c.Action {
	case "volume create", "network create":
		return resourceName.MatchString(c.Name)
	case "volume remove":
		return resourceName.MatchString(c.ID)
	case "image remove", "network remove", "container remove":
		return resourceID.MatchString(c.ID)
	case "network connect", "network disconnect":
		return resourceID.MatchString(c.ID) && resourceName.MatchString(c.Container)
	}
	return false
}
