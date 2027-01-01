package remote

import (
	"context"
	"errors"
	"io"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

// Terminal is an interactive PTY on a linked host.
type Terminal interface {
	io.ReadWriter
	Resize(cols, rows int) error
	Close() error
}

type sshTerminal struct {
	conn    *connection
	session *ssh.Session
	in      io.WriteCloser
	out     io.Reader
	stop    context.CancelFunc
}

func (t *sshTerminal) Read(p []byte) (int, error)  { return t.out.Read(p) }
func (t *sshTerminal) Write(p []byte) (int, error) { return t.in.Write(p) }
func (t *sshTerminal) Resize(cols, rows int) error { return t.session.WindowChange(rows, cols) }
func (t *sshTerminal) Close() error {
	t.stop()
	t.session.Close()
	t.conn.Close()
	return nil
}

// containerShell builds the only remote command a terminal can start. The ID
// is 64 hexadecimal characters, so nothing in it can be interpreted by a shell.
func containerShell(id string) (string, error) {
	if !ValidContainerID(id) {
		return "", errors.New("invalid container ID")
	}
	return "docker exec -it " + id + " sh -c 'command -v bash >/dev/null 2>&1 && exec bash; exec sh'", nil
}

// OpenTerminal starts the account's login shell, or a shell inside one
// container. The session lives until ctx ends or Close is called.
func (SSH) OpenTerminal(ctx context.Context, s model.Server, key []byte, container string, cols, rows int) (Terminal, error) {
	command := ""
	if container != "" {
		var e error
		if command, e = containerShell(container); e != nil {
			return nil, e
		}
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	session, e := c.client.NewSession()
	if e != nil {
		c.Close()
		return nil, ErrRemote
	}
	fail := func() (Terminal, error) {
		session.Close()
		c.Close()
		return nil, ErrRemote
	}
	in, e := session.StdinPipe()
	if e != nil {
		return fail()
	}
	out, e := session.StdoutPipe() // a PTY merges stderr into stdout
	if e != nil {
		return fail()
	}
	modes := ssh.TerminalModes{ssh.ECHO: 1, ssh.TTY_OP_ISPEED: 38400, ssh.TTY_OP_OSPEED: 38400}
	if e = session.RequestPty("xterm-256color", rows, cols, modes); e != nil {
		return fail()
	}
	if command == "" {
		e = session.Shell()
	} else {
		e = session.Start(command)
	}
	if e != nil {
		return fail()
	}
	alive, stop := context.WithCancel(ctx)
	go keepAlive(alive, c)
	return &sshTerminal{conn: c, session: session, in: in, out: out, stop: stop}, nil
}

// keepAlive closes the connection when the host stops answering, so a dead
// network cannot leave a terminal open indefinitely.
func keepAlive(ctx context.Context, c *connection) {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			dead := time.AfterFunc(15*time.Second, func() { c.client.Close() })
			_, _, e := c.client.SendRequest("keepalive@openssh.com", true, nil)
			dead.Stop()
			if e != nil {
				c.client.Close()
				return
			}
		}
	}
}
