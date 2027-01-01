package model

import (
	"strings"
	"time"
)

const (
	EnginePostgres = "postgres"
	EngineMySQL    = "mysql" // also MariaDB
	EngineRedis    = "redis" // also Valkey
	EngineFiles    = "files" // folders of any container
)

// DatabaseEngine tells which dump tool a container's image should include, or
// "" when Kumo cannot back it up.
func DatabaseEngine(image string) string {
	if ContainerKind(image) != KindDatabase {
		return ""
	}
	image = strings.ToLower(image)
	for _, word := range []string{"postgres", "postgis", "timescaledb", "pgvector"} {
		if strings.Contains(image, word) {
			return EnginePostgres
		}
	}
	for _, word := range []string{"mysql", "mariadb", "percona"} {
		if strings.Contains(image, word) {
			return EngineMySQL
		}
	}
	for _, word := range []string{"redis", "valkey"} {
		if strings.Contains(image, word) {
			return EngineRedis
		}
	}
	return ""
}

const (
	BackupRunning = "running"
	BackupOK      = "ok"
	BackupFailed  = "failed"
)

type Backup struct {
	ID         string     `json:"id"`
	ServerID   string     `json:"serverId"`
	ServerName string     `json:"serverName"`
	Container  string     `json:"container"` // name
	Engine     string     `json:"engine"`
	Paths      []string   `json:"paths,omitempty"` // folders, for EngineFiles
	Scheduled  bool       `json:"scheduled"`
	By         string     `json:"-"` // who asked for it, for the audit
	Status     string     `json:"status"`
	Error      string     `json:"error,omitempty"`
	Size       int64      `json:"size"`     // file on disk
	DumpSize   int64      `json:"dumpSize"` // before compression; grows while it runs
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"`
	// The second destination: which one has it and with what name.
	Tested      *Tested `json:"tested,omitempty"` // the last time it was restored apart
	OffsiteDest string  `json:"-"`
	OffsiteName string  `json:"-"`
	Offsite     bool    `json:"offsite"` // it is in the present one
}

// Folder is a place of a container whose content outlives it.
type Folder struct {
	Path   string `json:"path"`
	Source string `json:"source"`
	Size   int64  `json:"size"` // -1: unknown
}

// Restore is the progress of putting a copy of folders back.
type Restore struct {
	Backup string `json:"backup"`
	Status string `json:"status"` // as in Backup
	Aside  string `json:"aside"`  // name of the new folder; empty: replaced
	Error  string `json:"error,omitempty"`
	Bytes  int64  `json:"bytes"`
}

// BackupPlan makes a daily copy of one container and keeps the newest ones. A
// container can have one for its database and one for its folders.
type BackupPlan struct {
	ServerID  string    `json:"serverId"`
	Container string    `json:"container"`
	Keep      int       `json:"keep"`
	NextAt    time.Time `json:"nextAt"`
	Files     bool      `json:"files"`
	Paths     []string  `json:"paths,omitempty"`
}

const (
	AlertBackup  = "backup_failed"
	AlertOffsite = "backup_offsite"
)

// BackupTarget names a plan in alerts and in the audit log.
func BackupTarget(container string, files bool) string {
	if files {
		return container + " (files)"
	}
	return container
}
