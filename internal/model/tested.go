package model

import "time"

// AlertRestore: a copy could not be restored in a test.
const AlertRestore = "backup_test"

// Tested is how a copy behaved when it was restored apart, to see if it works.
type Tested struct {
	At    time.Time `json:"at"`
	Error string    `json:"error,omitempty"`
	// What was found inside.
	Databases int64 `json:"databases,omitempty"`
	Tables    int64 `json:"tables,omitempty"`
	Keys      int64 `json:"keys,omitempty"`
	Files     int64 `json:"files,omitempty"`
}
