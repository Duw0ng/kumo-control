package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/Duw0ng/kumo-control/internal/backup"
	"github.com/Duw0ng/kumo-control/internal/remote"
	"github.com/Duw0ng/kumo-control/internal/security"
	"github.com/Duw0ng/kumo-control/internal/store"
)

const usage = `usage:
  kumo                                       starts the panel
  kumo new-key                               prints a new master key
  kumo decrypt-backup FILE.kumobak OUTPUT    needs KUMO_MASTER_KEY
  kumo export FILE.kumoself                  copies Kumo itself, also while it runs
  kumo import [--replace] FILE.kumoself      puts that copy in this database
  kumo health                                tells whether the panel answers
  kumo reach HOST:PORT                       tells whether an SSH server answers
  kumo release-manifest DIR VERSION CHANGELOG
                                             describes the files of a version
FILE can be "-". export and import need DATABASE_URL and KUMO_MASTER_KEY.`

// command runs maintenance tasks apart from the panel.
func command(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var e error
	n := len(args)
	switch {
	case n == 1 && args[0] == "new-key":
		key := make([]byte, 32)
		if _, e = rand.Read(key); e == nil {
			fmt.Println(base64.StdEncoding.EncodeToString(key))
		}
	case n == 3 && args[0] == "decrypt-backup":
		e = decryptBackup(args[1], args[2])
	case n == 2 && args[0] == "export":
		e = exportSelf(ctx, args[1])
	case n == 2 && args[0] == "import":
		e = importSelf(ctx, args[1], false)
	case n == 3 && args[0] == "import" && args[1] == "--replace":
		e = importSelf(ctx, args[2], true)
	case n == 1 && args[0] == "server-compose":
		fmt.Print(remote.HomeCompose())
	case n == 5 && args[0] == "release-manifest":
		e = releaseManifest(args[1], args[2], args[3], args[4])
	case n == 1 && args[0] == "health":
		e = health(ctx)
	case n == 2 && args[0] == "reach":
		e = reach(args[1])
	default:
		fmt.Fprintln(os.Stderr, usage)
		return 2
	}
	if e != nil {
		fmt.Fprintf(os.Stderr, "kumo %s: %v\n", args[0], e)
		return 1
	}
	return 0
}

func openVault() (*security.Vault, error) {
	vault, e := security.NewVault(os.Getenv("KUMO_MASTER_KEY"))
	if old := os.Getenv("KUMO_PREVIOUS_MASTER_KEY"); e == nil && old != "" {
		vault, e = vault.WithPrevious(old)
	}
	return vault, e
}

// create never replaces a file, and removes it when the work fails: half a
// copy would look whole.
func create(name string, work func(io.Writer) error) error {
	if name == "-" {
		return work(os.Stdout)
	}
	out, e := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if e != nil {
		return e
	}
	e = work(out)
	if ce := out.Close(); e == nil {
		e = ce
	}
	if e != nil {
		os.Remove(name)
	}
	return e
}

func decryptBackup(from, to string) error {
	vault, e := openVault()
	if e != nil {
		return e
	}
	in, e := os.Open(from)
	if e != nil {
		return e
	}
	defer in.Close()
	return create(to, func(w io.Writer) error { return backup.Decrypt(vault, in, w) })
}

func exportSelf(ctx context.Context, to string) error {
	vault, e := openVault()
	if e != nil {
		return e
	}
	db, e := store.Reader(ctx, os.Getenv("DATABASE_URL"))
	if e != nil {
		return errors.New("could not open the database")
	}
	defer db.Close()
	return create(to, func(w io.Writer) error {
		return backup.SealSelf(vault, w, func(w io.Writer) error { return db.Export(ctx, w) })
	})
}

func importSelf(ctx context.Context, from string, replace bool) error {
	vault, e := openVault()
	if e != nil {
		return e
	}
	in := os.Stdin
	if from != "-" {
		if in, e = os.Open(from); e != nil {
			return e
		}
		defer in.Close()
	}
	plain, e := backup.OpenSelf(vault, in)
	if e != nil {
		return errors.New("the file is damaged or was made with another master key")
	}
	db, e := store.Open(ctx, os.Getenv("DATABASE_URL"))
	if errors.Is(e, store.ErrLeaseLost) {
		return errors.New("stop Kumo first")
	}
	if e != nil {
		return errors.New("could not open the database")
	}
	defer db.Close()
	copies := backup.New(db, nil, vault, os.Getenv("KUMO_BACKUP_DIR"))
	here, e := copies.Local(ctx)
	if e != nil {
		return e
	}
	if e = db.Import(ctx, plain, replace); errors.Is(e, store.ErrNotEmpty) {
		return errors.New("this Kumo already has servers; --replace erases what it has")
	} else if e != nil {
		return e
	}
	if e = copies.Adopt(ctx, here); e != nil {
		return fmt.Errorf("the copy is in place, but the list of backups was not reviewed: %w", e)
	}
	fmt.Println("imported")
	return nil
}

func health(ctx context.Context) error {
	_, port, e := net.SplitHostPort(env("KUMO_LISTEN", "127.0.0.1:8080"))
	if e != nil {
		return e
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	r, e := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:"+port+"/api/v1/health/ready", nil)
	if e != nil {
		return e
	}
	answer, e := http.DefaultClient.Do(r)
	if e != nil {
		return e
	}
	defer answer.Body.Close()
	if answer.StatusCode != 200 {
		return errors.New(answer.Status)
	}
	return nil
}

func reach(address string) error {
	c, e := net.DialTimeout("tcp", address, 4*time.Second)
	if e != nil {
		return e
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(4 * time.Second))
	line, e := bufio.NewReader(io.LimitReader(c, 1024)).ReadString('\n')
	if e != nil || !strings.HasPrefix(line, "SSH-") {
		return errors.New("something answers, but it is not SSH")
	}
	return nil
}
