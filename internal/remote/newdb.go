package remote

import (
	"context"
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

var (
	ErrDatabaseName  = errors.New("use lowercase letters, numbers and _, starting with a letter")
	ErrDatabaseTaken = errors.New("that database or user already exists")
	ErrDatabaseUser  = errors.New("the password of that user is not changed from here")
	ErrDatabaseFail  = errors.New("the database refused the change")

	sqlName  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,30}$`)
	reserved = []string{"postgres", "template0", "template1", "mysql", "sys", "information_schema", "performance_schema", "root", "admin", "public", "none", "user", "all", "default"}
)

func newPassword() (string, error) {
	const letters = "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789"
	out := make([]byte, 28)
	for i := range out {
		n, e := rand.Int(rand.Reader, big.NewInt(int64(len(letters))))
		if e != nil {
			return "", e
		}
		out[i] = letters[n.Int64()]
	}
	return string(out), nil
}

// databaseOrders writes the SQL. Names passed a strict pattern and the password
// is made here, so there is nothing to escape.
func databaseOrders(engine string, d model.NewDatabase) string {
	if engine == model.EnginePostgres {
		// Otherwise the log of the server could keep the password.
		quiet := "set log_statement = 'none'; set log_min_duration_statement = -1; set log_min_error_statement = 'panic';\n"
		if d.Database == "" {
			return quiet + `alter role "` + d.User + `" password '` + d.Password + "';\n"
		}
		return quiet + `create role "` + d.User + `" login password '` + d.Password + "';\n" + `create database "` + d.Database + `" owner "` + d.User + "\";\n" + `revoke connect, temporary on database "` + d.Database + "\" from public;\n"
	}
	if d.Database == "" {
		return "alter user '" + d.User + "'@'%' identified by '" + d.Password + "';\n"
	}
	// In a permission, _ stands for any letter.
	return "create database `" + d.Database + "` character set utf8mb4;\ncreate user '" + d.User + "'@'%' identified by '" + d.Password + "';\ngrant all privileges on `" + strings.ReplaceAll(d.Database, "_", `\_`) + "`.* to '" + d.User + "'@'%';\n"
}

// undoOrders removes what a creation left halfway. They ran on names that did
// not exist a moment before.
func undoOrders(engine string, d model.NewDatabase) string {
	if engine == model.EnginePostgres {
		return `drop database if exists "` + d.Database + "\";\n" + `drop role if exists "` + d.User + "\";\n"
	}
	return "drop database if exists `" + d.Database + "`;\ndrop user if exists '" + d.User + "'@'%';\n"
}

// MakeDatabase creates a database with a user of its own. Without a database it
// gives an existing user a new password.
func (r SSH) MakeDatabase(ctx context.Context, s model.Server, key []byte, id, engine, database, user string) (model.NewDatabase, error) {
	out := model.NewDatabase{Database: database, User: user}
	if !s.Control || !s.Backup || !ValidContainerID(id) || engine != model.EnginePostgres && engine != model.EngineMySQL {
		return out, errors.New("change not allowed")
	}
	if !sqlName.MatchString(user) || slices.Contains(reserved, user) || database != "" && (!sqlName.MatchString(database) || slices.Contains(reserved, database) || strings.HasPrefix(database, "pg_") || strings.HasPrefix(user, "pg_")) {
		return out, ErrDatabaseName
	}
	now, e := r.DatabaseStatus(ctx, s, key, id, engine)
	if e != nil {
		return out, e
	}
	known := slices.IndexFunc(now.Users, func(u model.DatabaseUser) bool { return u.Name == user })
	if database != "" {
		if known >= 0 || slices.ContainsFunc(now.Databases, func(d model.DatabaseEntry) bool { return strings.EqualFold(d.Name, database) }) {
			return out, ErrDatabaseTaken
		}
	} else if known < 0 || now.Users[known].Admin || !now.Users[known].Login || engine == model.EngineMySQL && now.Users[known].Host != "%" {
		return out, ErrDatabaseUser // programs depend on the administrator
	}
	if out.Password, e = newPassword(); e != nil {
		return out, e
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return out, e
	}
	defer c.Close()
	run := func(orders string) error {
		session, e := c.client.NewSession()
		if e != nil {
			return ErrRemote
		}
		defer session.Close()
		session.Stdin, session.Stdout, session.Stderr = strings.NewReader(orders), io.Discard, io.Discard
		if e = session.Run("docker exec -i " + id + " sh -c " + quote(askScripts[engine])); e != nil {
			var exit *ssh.ExitError
			if errors.As(e, &exit) {
				return ErrDatabaseFail
			}
			return ErrInterrupted
		}
		return nil
	}
	if e = run(databaseOrders(engine, out)); e != nil {
		out.Password = ""
		if database != "" && errors.Is(e, ErrDatabaseFail) {
			run(undoOrders(engine, out))
		}
	}
	return out, e
}
