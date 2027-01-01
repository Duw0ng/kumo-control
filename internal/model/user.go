package model

import (
	"regexp"
	"time"
)

// OwnerID is the account whose password lives in the configuration. It always
// exists and can do everything.
const (
	OwnerID   = "owner"
	OwnerName = "admin"
)

// Level is what an account may do on one server. Each one includes the ones
// before it. No level means that the server does not exist for that account.
type Level int

const (
	LevelNone    Level = iota
	LevelView          // state, metrics, history
	LevelOperate       // logs; start, stop, restart, pause
	LevelManage        // everything a shell on that server can do
)

var levelNames = map[string]Level{"view": LevelView, "operate": LevelOperate, "manage": LevelManage}

func ParseLevel(s string) Level { return levelNames[s] }
func (l Level) String() string {
	for name, v := range levelNames {
		if v == l {
			return name
		}
	}
	return ""
}

var (
	userName = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]{1,31}$`)
	reserved = map[string]bool{OwnerName: true, OwnerID: true, "kumo": true, "system": true, "schedule": true, "anonymous": true, "root": true}
)

func ValidUserName(n string) bool { return userName.MatchString(n) && !reserved[n] }

type User struct {
	ID         string            `json:"id"`
	Name       string            `json:"name"`
	Admin      bool              `json:"admin"`
	Disabled   bool              `json:"disabled"`
	MustChange bool              `json:"mustChange"` // has a temporary password
	TOTP       bool              `json:"totp"`
	Recovery   int               `json:"recovery"` // recovery codes left
	Grants     map[string]string `json:"grants"`   // server to level
	CreatedAt  time.Time         `json:"createdAt"`
	LastLogin  *time.Time        `json:"lastLogin"`

	PasswordHash []byte `json:"-"`
	Secret       []byte `json:"-"` // of the second factor, encrypted
	Pending      []byte `json:"-"` // the same, before it is confirmed
}

func (u User) Owner() bool { return u.ID == OwnerID }

// Level is denied unless something grants it.
func (u User) Level(server string) Level {
	if server == "" || u.Disabled {
		return LevelNone
	}
	if u.Admin {
		return LevelManage
	}
	return ParseLevel(u.Grants[server])
}

// Manages tells whether the account manages any server.
func (u User) Manages() bool {
	for _, level := range u.Grants {
		if ParseLevel(level) == LevelManage {
			return !u.Disabled
		}
	}
	return u.Admin && !u.Disabled
}

type Session struct {
	Hash      []byte    `json:"-"`
	UserID    string    `json:"-"`
	Stamp     []byte    `json:"-"` // ties the owner's sessions to the configured password
	ID        string    `json:"id"`
	IP        string    `json:"ip"`
	Agent     string    `json:"agent"`
	Remember  bool      `json:"remember"`
	Current   bool      `json:"current"`
	CreatedAt time.Time `json:"createdAt"`
	SeenAt    time.Time `json:"seenAt"`
	ExpiresAt time.Time `json:"expiresAt"`
}
