package model

import "time"

// LinuxUser is a person's account in the server, not one of a program.
type LinuxUser struct {
	Name    string     `json:"name"`
	UID     int        `json:"uid"`
	Home    string     `json:"home"`
	Admin   bool       `json:"admin"`
	Docker  bool       `json:"docker"` // as good as an administrator
	Locked  bool       `json:"locked"`
	Current bool       `json:"current"` // the one Kumo enters with
	Keys    []LinuxKey `json:"keys"`
}
type LinuxKey struct {
	Type        string `json:"type"`
	Comment     string `json:"comment"`
	Fingerprint string `json:"fingerprint"`
	Kumo        bool   `json:"kumo"` // the key Kumo enters with
}

// LinuxChange is one thing to do: create, delete, lock, unlock, key or unkey.
type LinuxChange struct {
	Action string `json:"action"`
	Name   string `json:"name"`
	Key    string `json:"key"`   // public key, or the fingerprint to remove
	Admin  bool   `json:"admin"` // only for create
}

// DropDatabase names one database, or one user with its host (MySQL).
type DropDatabase struct {
	Database string `json:"database"`
	User     string `json:"user"`
	Host     string `json:"host"`
}

// NewDatabase answers with a password that is shown once and kept nowhere.
type NewDatabase struct {
	Database string `json:"database,omitempty"`
	User     string `json:"user"`
	Password string `json:"password"`
}

// SiteCertificate is what the server shows for one of its names.
type SiteCertificate struct {
	Host    string     `json:"host"`
	Issuer  string     `json:"issuer,omitempty"`
	From    *time.Time `json:"from,omitempty"`
	Expires *time.Time `json:"expires,omitempty"`
	Error   string     `json:"error,omitempty"` // none, name, expired, unknown
}
