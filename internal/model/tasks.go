package model

import "time"

const AlertTask = "task_failed"

// Task is a scheduled task made by Kumo. It lives in the crontab of the SSH
// user, so it runs with Kumo closed.
type Task struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	Schedule string    `json:"schedule"`
	Command  string    `json:"command"`
	Paused   bool      `json:"paused"`
	Next     string    `json:"next,omitempty"`  // with the offset of the server
	Since    int64     `json:"since,omitempty"` // running now, started at
	Runs     []TaskRun `json:"runs"`            // newest first
}
type TaskRun struct {
	At      int64 `json:"at"` // seconds
	Seconds int64 `json:"seconds"`
	Code    int   `json:"code"`
}

// OtherTask was not made by Kumo and is only shown.
type OtherTask struct {
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
	User     string `json:"user,omitempty"`
	Where    string `json:"where"`
	Next     string `json:"next,omitempty"`
}
type Timer struct {
	Name string `json:"name"`
	Next int64  `json:"next,omitempty"`
	Last int64  `json:"last,omitempty"`
}
type Tasks struct {
	User   string      `json:"user"`
	Zone   string      `json:"zone"`
	Now    time.Time   `json:"now"`
	Active bool        `json:"active"` // the cron service is running
	Tasks  []Task      `json:"tasks"`
	Others []OtherTask `json:"others"`
	Timers []Timer     `json:"timers"`
}

// TaskChange is what was asked for. An empty ID with a command makes a new one.
type TaskChange struct {
	ID       string `json:"id"`
	Action   string `json:"action"` // save, pause, resume, run or delete
	Name     string `json:"name"`
	Schedule string `json:"schedule"`
	Command  string `json:"command"`
}

// TaskState is how a task ended the last time, as monitoring sees it.
type TaskState struct {
	Name string
	Code int
}
