package remote

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

var (
	ErrIdentity = errors.New("SSH host fingerprint mismatch")
	ErrConnect  = errors.New("SSH connection or authentication failed")
	ErrLinux    = errors.New("remote host is not a supported Linux server")
	ErrDocker   = errors.New("Docker socket unavailable; verify Docker and SSH account permissions")
	ErrRemote   = errors.New("remote operation failed")
)

type Manager interface {
	Verify(context.Context, model.Server, []byte) error
	Snapshot(context.Context, model.Server, []byte) (model.Snapshot, error)
	Action(context.Context, model.Server, []byte, string, string) error
	Inspect(context.Context, model.Server, []byte, string) (model.ContainerState, error)
	Details(context.Context, model.Server, []byte, string) (model.ContainerDetails, error)
	Logs(context.Context, model.Server, []byte, string) (string, error)
	WatchUsage(ctx context.Context, s model.Server, key []byte, every time.Duration, emit func(model.LiveSample) error) error
	Project(ctx context.Context, s model.Server, key []byte, name string) ([]model.ProjectContainer, error)
	Inventory(ctx context.Context, s model.Server, key []byte) (model.Inventory, error)
	ChangeResource(ctx context.Context, s model.Server, key []byte, c model.ResourceChange, confirm string) (string, error)
	Service(ctx context.Context, s model.Server, key []byte, name string) (model.ServiceDetail, error)
	DatabaseStatus(ctx context.Context, s model.Server, key []byte, id, engine string) (model.DatabaseStatus, error)
	SetVariables(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, values map[string]string, profiles []string) error
	Firewall(ctx context.Context, s model.Server, key []byte) (model.Firewall, error)
	PlanMove(ctx context.Context, from, to model.Server, fromKey, toKey []byte, project string) (model.MovePlan, error)
	MoveProject(ctx context.Context, from, to model.Server, fromKey, toKey []byte, project string, keep bool, out io.Writer) (string, error)
	PlanHome(ctx context.Context, s model.Server, key []byte) (model.HomePlan, error)
	InstallHome(ctx context.Context, s model.Server, key []byte, want model.Home, again bool, files func(arch string) (model.HomeFiles, error), data func(io.Writer) error, out io.Writer) (model.Home, bool, error)
	SwitchHome(ctx context.Context, s model.Server, key []byte, on bool) error
	CopyHome(ctx context.Context, s model.Server, key []byte, out io.Writer) error
	OpenTunnel(ctx context.Context, s model.Server, key []byte, port int) (*Tunnel, error)
	EnableFirewall(ctx context.Context, s model.Server, key []byte, ports []model.FirewallRule) (model.Firewall, error)
	LinuxUsers(ctx context.Context, s model.Server, key []byte) ([]model.LinuxUser, error)
	ChangeLinuxUser(ctx context.Context, s model.Server, key []byte, change model.LinuxChange) ([]model.LinuxUser, error)
	DropDatabase(ctx context.Context, s model.Server, key []byte, id, engine string, d model.DropDatabase) error
	MakeDatabase(ctx context.Context, s model.Server, key []byte, id, engine, database, user string) (model.NewDatabase, error)
	Certificates(ctx context.Context, s model.Server, key []byte) ([]model.SiteCertificate, error)
	Tasks(ctx context.Context, s model.Server, key []byte) (model.Tasks, error)
	ChangeTask(ctx context.Context, s model.Server, key []byte, id string, change model.TaskChange) (model.Tasks, error)
	TaskOutput(ctx context.Context, s model.Server, key []byte, id string) (string, error)
	ChangeFirewall(ctx context.Context, s model.Server, key []byte, open *model.FirewallRule, text string, v6 bool) (model.Firewall, error)
	CopyProject(ctx context.Context, s model.Server, key []byte, project, name, branch string) (model.ProjectCopy, error)
	ChangeService(ctx context.Context, s model.Server, key []byte, name, action string) (model.ServiceDetail, error)
	VolumeSizes(ctx context.Context, s model.Server, key []byte) (map[string]int64, error)
	FollowLogs(ctx context.Context, s model.Server, key []byte, id string, out func([]byte) error, state func(string) error) error
	ComposePlan(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, choices map[string]bool) (model.ComposePlan, error)
	GitKey(ctx context.Context, s model.Server, key []byte, project string) (string, error)
	GitStatus(ctx context.Context, s model.Server, key []byte, project string) (model.GitStatus, error)
	GitMove(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, out io.Writer) (model.GitMove, error)
	RunClone(ctx context.Context, s model.Server, key []byte, name, address, branch string, out io.Writer) (int, error)
	CreateProject(ctx context.Context, s model.Server, key []byte, name string, write func(*tar.Writer) error) error
	StageUpload(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, write func(*tar.Writer) error) (model.Upload, error)
	UploadMove(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, out io.Writer) (model.GitMove, error)
	Uploads(ctx context.Context, s model.Server, key []byte, project string) ([]model.UploadedVersion, error)
	InspectProject(ctx context.Context, s model.Server, key []byte, name string) (model.Imported, error)
	ListProjects(ctx context.Context, s model.Server, key []byte) ([]string, error)
	RunCompose(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, action string, out io.Writer) (int, error)
	ComposeVersions(ctx context.Context, s model.Server, key []byte, project string) ([]model.ComposeVersion, error)
	ComposeVersion(ctx context.Context, s model.Server, key []byte, project, id string) ([]model.VersionFile, error)
	RestoreVersion(ctx context.Context, s model.Server, key []byte, project, id string) error
	Proxy(ctx context.Context, s model.Server, key []byte) (model.Proxy, error)
	Publish(ctx context.Context, s model.Server, key []byte, site model.SiteRequest) (model.SiteResult, error)
	JoinProxy(ctx context.Context, s model.Server, key []byte, container string) (string, error)
	Unpublish(ctx context.Context, s model.Server, key []byte, host string) error
	System(ctx context.Context, s model.Server, key []byte) (model.System, error)
	DumpDatabase(ctx context.Context, s model.Server, key []byte, id, engine string, out io.Writer) error
	TryRestore(ctx context.Context, s model.Server, key []byte, id, engine, name string, size int64, in io.Reader) (model.Tested, error)
	Folders(ctx context.Context, s model.Server, key []byte, id string) ([]model.Folder, error)
	CopyFolders(ctx context.Context, s model.Server, key []byte, id string, paths []string, out io.Writer) error
	RestoreFolders(ctx context.Context, s model.Server, key []byte, id string, roots []string, aside string, in io.Reader) error
	OpenFiles(ctx context.Context, s model.Server, key []byte) (*Files, error)
	OpenTerminal(ctx context.Context, s model.Server, key []byte, container string, cols, rows int) (Terminal, error)
}
type SSH struct{}

// HostAliases says by which name to reach some servers from here: a Kumo in a
// container often cannot use the public address of its own server.
var HostAliases map[string]string

// ParseAliases reads "ADDRESS=NAME,ADDRESS=NAME".
func ParseAliases(text string) (map[string]string, error) {
	out := map[string]string{}
	for _, x := range strings.Split(text, ",") {
		if x = strings.TrimSpace(x); x == "" {
			continue
		}
		from, to, ok := strings.Cut(x, "=")
		if !ok || from == "" || to == "" || strings.ContainsAny(to, "=/: ") {
			return nil, errors.New("invalid KUMO_HOST_ALIASES")
		}
		out[from] = to
	}
	return out, nil
}

type connection struct {
	client *ssh.Client
	cancel func() bool
}

func (c *connection) Close() { c.cancel(); c.client.Close() }
func connect(ctx context.Context, s model.Server, key []byte) (*connection, error) {
	signer, e := ssh.ParsePrivateKey(key)
	if e != nil {
		return nil, errors.New("invalid or encrypted SSH private key")
	}
	var mismatch atomic.Bool
	cfg := &ssh.ClientConfig{User: s.Username, HostKeyAlgorithms: []string{ssh.KeyAlgoED25519}, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)}, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		if subtle.ConstantTimeCompare([]byte(ssh.FingerprintSHA256(k)), []byte(s.Fingerprint)) != 1 {
			mismatch.Store(true)
			return ErrIdentity
		}
		return nil
	}}
	host := s.Host
	if near := HostAliases[host]; near != "" {
		host = near // the identity is still checked
	}
	addr := net.JoinHostPort(host, strconv.Itoa(s.Port))
	d := net.Dialer{Timeout: 5 * time.Second}
	raw, e := d.DialContext(ctx, "tcp", addr)
	if e != nil {
		if timedOut(ctx, e) {
			return nil, ErrTimeout
		}
		return nil, ErrUnreachable
	}
	deadline := time.Now().Add(10 * time.Second)
	if t, ok := ctx.Deadline(); ok && t.Before(deadline) {
		deadline = t
	}
	raw.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { raw.Close() })
	conn, chans, reqs, e := ssh.NewClientConn(raw, addr, cfg)
	if e != nil {
		stop()
		raw.Close()
		if mismatch.Load() {
			return nil, ErrIdentity
		}
		if timedOut(ctx, e) {
			return nil, ErrTimeout
		}
		if strings.Contains(strings.ToLower(e.Error()), "unable to authenticate") {
			return nil, ErrAuth
		}
		return nil, ErrConnect
	}
	// The handshake is short, but the subsequent operation owns its own
	// deadline. A slow database shutdown must not inherit the handshake cap.
	if t, ok := ctx.Deadline(); ok {
		raw.SetDeadline(t)
	} else {
		raw.SetDeadline(time.Time{})
	}
	return &connection{ssh.NewClient(conn, chans, reqs), stop}, nil
}

type capped struct {
	bytes.Buffer
	max int
}

func (b *capped) Write(p []byte) (int, error) {
	if len(p) > b.max-b.Len() {
		return 0, errors.New("remote response too large")
	}
	return b.Buffer.Write(p)
}
func (c *connection) command(command string) (string, error) {
	s, e := c.client.NewSession()
	if e != nil {
		return "", ErrRemote
	}
	defer s.Close()
	out := &capped{max: 256 * 1024}
	s.Stdout = out
	s.Stderr = io.Discard
	if e = s.Run(command); e != nil {
		return "", ErrRemote
	}
	return out.String(), nil
}
func (SSH) Verify(ctx context.Context, s model.Server, key []byte) error {
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	os, e := c.command("uname -s")
	if e != nil {
		if timedOut(ctx, e) {
			return ErrTimeout
		}
		return e
	}
	if strings.TrimSpace(os) != "Linux" {
		return ErrLinux
	}
	return nil
}

const metricCommand = `LC_ALL=C; export LC_ALL
net() { cat /proc/uptime; for i in /sys/class/net/*; do [ -e "$i/device" ] && printf '%s %s\n' "$(cat "$i/statistics/rx_bytes")" "$(cat "$i/statistics/tx_bytes")"; done; i=$(awk '$2=="00000000"{print $1;exit}' /proc/net/route 2>/dev/null); [ -n "$i" ] && printf 'route %s %s\n' "$(cat "/sys/class/net/$i/statistics/rx_bytes")" "$(cat "/sys/class/net/$i/statistics/tx_bytes")"; } 2>/dev/null
printf '@hostname\n'; hostname
printf '@os\n'; cat /etc/os-release 2>/dev/null
printf '@cpu1\n'; head -n 1 /proc/stat
printf '@cores\n'; getconf _NPROCESSORS_ONLN
printf '@mem\n'; cat /proc/meminfo
printf '@disk\n'; df -Pk /
printf '@uptime\n'; cat /proc/uptime
printf '@temp\n'; for i in /sys/class/thermal/thermal_zone*; do [ -r "$i/temp" ] && echo "$(cat "$i/type") $(cat "$i/temp")"; done 2>/dev/null
for i in /sys/class/hwmon/hwmon*; do for f in "$i"/temp*_input; do [ -r "$f" ] && echo "$(cat "$i/name") $(cat "$f")"; done; done 2>/dev/null
printf '@net1\n'; net
printf '@tasks\n'; for f in "$HOME"/.kumo/tasks/*.runs; do i=${f%.runs}; [ -f "$i.sh" ] && [ ! -e "$i.paused" ] && printf '%s|%s\n' "$(tail -n 1 "$f")" "$(head -n 1 "$i.sh")"; done 2>/dev/null; echo
sleep 0.3
printf '@cpu2\n'; head -n 1 /proc/stat
printf '@net2\n'; net
`

func (SSH) Snapshot(ctx context.Context, s model.Server, key []byte) (model.Snapshot, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.Snapshot{}, e
	}
	defer c.Close()
	out, e := c.command(metricCommand)
	if e != nil {
		if timedOut(ctx, e) {
			return model.Snapshot{}, ErrTimeout
		}
		return model.Snapshot{}, e
	}
	snap := model.Snapshot{Metrics: parseMetrics(out), Containers: []model.Container{}}
	d, e := newDocker(ctx, c.client)
	if e != nil {
		snap.DockerErrorCode, snap.DockerError = ErrorInfo(e)
		return snap, nil
	}
	defer d.close()
	snap.DockerVersion = d.version
	list, e := d.containers(ctx)
	if e != nil {
		snap.DockerErrorCode, snap.DockerError = ErrorInfo(e)
		return snap, nil
	}
	snap.DockerAvailable = true
	snap.Containers = list
	return snap, nil
}
func (SSH) Action(ctx context.Context, s model.Server, key []byte, id, action string) error {
	if !s.Control {
		return errors.New("container control disabled")
	}
	if !ValidContainerID(id) || !validAction(action) {
		return errors.New("invalid container operation")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return e
	}
	defer d.close()
	return d.action(ctx, id, action)
}
func (SSH) Logs(ctx context.Context, s model.Server, key []byte, id string) (string, error) {
	if !ValidContainerID(id) {
		return "", fmt.Errorf("invalid container ID")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return "", e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return "", e
	}
	defer d.close()
	return d.logs(ctx, id)
}

func (SSH) Inspect(ctx context.Context, s model.Server, key []byte, id string) (model.ContainerState, error) {
	if !ValidContainerID(id) {
		return model.ContainerState{}, errors.New("invalid container ID")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.ContainerState{}, e
	}
	defer c.Close()
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return model.ContainerState{}, e
	}
	defer d.close()
	return d.inspect(ctx, id)
}
