package remote

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// Moving a project: its folder, its volumes and the images it cannot download
// go through Kumo from one server to the other. The original is stopped, never
// deleted, and comes back if anything fails.

var (
	ErrMoveSame  = errors.New("choose another server")
	errMoveData  = errors.New("the data could not be copied")
	errMoveStart = errors.New("it does not work in the other server")
)

const moveMount = "kumo-data"

type moveConfig struct {
	Services map[string]copyService
	Volumes  map[string]struct {
		Name       string
		External   bool
		Driver     string
		DriverOpts map[string]string `json:"driver_opts"`
	}
	Networks         map[string]copyShared
	Secrets, Configs map[string]struct{ File string }
}

// moveImage is an image the other server needs.
type moveImage struct {
	Name   string // as the project calls it
	ID     string // the one in use here
	Digest string // how to ask the registry for exactly that one
	Size   int64
}

type mover struct {
	from, to   *connection
	project    string
	source     model.ComposeSource
	command    string // Compose, in the original
	config     moveConfig
	images     []moveImage
	running    []string
	always     []string // containers that Docker would start again by itself
	home       string   // of the destination
	sameArch   bool
	ids        [4]int // user and group here, user and group there
	hasKey     bool
	plan       model.MovePlan
	out        io.Writer
	part       string // temporary folder in the destination
	made       []string
	placed, up bool
	rest       context.CancelFunc // ends the signs of life to the watchman
}

func (m *mover) target() string { return m.home + "/kumo/" + m.project }
func (m *mover) say(format string, a ...any) {
	if m.out != nil {
		fmt.Fprintf(m.out, format+"\n", a...)
	}
}

func inDir(p, dir string) bool {
	return p == dir || strings.HasPrefix(p, strings.TrimSuffix(dir, "/")+"/")
}

// hostPath: these belong to the machine and mean the same in the other one.
func hostPath(p string, readOnly bool) bool {
	if slices.Contains([]string{"/var/run/docker.sock", "/run/docker.sock", "/etc/localtime", "/etc/timezone"}, p) {
		return true
	}
	return readOnly && slices.ContainsFunc([]string{"/proc", "/sys", "/dev", "/lib/modules", "/etc/ssl/certs", "/var/lib/docker/containers"}, func(d string) bool { return inDir(p, d) })
}

func (SSH) openMove(ctx context.Context, from, to model.Server, fromKey, toKey []byte, project string, out io.Writer) (m *mover, e error) {
	if from.ID == to.ID {
		return nil, ErrMoveSame
	}
	if !from.Terminal || !to.Terminal {
		return nil, errors.New("terminal and files disabled")
	}
	m = &mover{project: project, out: out, rest: func() {}}
	if m.from, e = connect(ctx, from, fromKey); e != nil {
		return nil, e
	}
	if m.to, e = connect(ctx, to, toKey); e != nil {
		m.from.Close()
		return nil, e
	}
	if e = m.look(ctx); e != nil {
		m.close()
		return nil, e
	}
	return m, nil
}
func (m *mover) close() { m.from.Close(); m.to.Close() }

// PlanMove looks at both servers and changes nothing.
func (r SSH) PlanMove(ctx context.Context, from, to model.Server, fromKey, toKey []byte, project string) (model.MovePlan, error) {
	m, e := r.openMove(ctx, from, to, fromKey, toKey, project, nil)
	if e != nil {
		return model.MovePlan{}, e
	}
	defer m.close()
	return m.plan, nil
}

const moveThere = `LC_ALL=C; export LC_ALL
echo '@arch'; uname -m; echo '@ids'; id -u; id -g; echo '@home'; printf '%s\n' "$HOME"
echo '@compose'; docker compose version --short 2>/dev/null
echo '@busy'; { ss -H -tuln 2>/dev/null | awk '{print $1 "/" $5}' | sed 's#/.*:#/#'; }
echo '@names'; docker ps -a --format '{{.Names}}' 2>/dev/null
echo '@volumes'; docker volume ls -q 2>/dev/null
echo '@networks'; docker network ls --format '{{.Name}}' 2>/dev/null
echo '@free'; df -Pk "$(docker info -f '{{.DockerRootDir}}' 2>/dev/null)" 2>/dev/null | awk 'NR==2{print $4}'; df -Pk "$HOME" | awk 'NR==2{print $4}'
echo '@exists'; [ -e "$HOME/kumo/"PROJECT ] && echo yes
exit 0`

func (m *mover) look(ctx context.Context) error {
	p := &m.plan
	*p = model.MovePlan{Project: m.project, Services: []string{}, Running: []string{}, Volumes: []string{}, Ports: []string{}, Problems: []model.MoveNote{}, Notes: []model.MoveNote{}}
	problem := func(code, detail string) {
		p.Problems = append(p.Problems, model.MoveNote{Code: code, Detail: cleanReason(detail)})
	}
	note := func(code, detail string) {
		p.Notes = append(p.Notes, model.MoveNote{Code: code, Detail: cleanReason(detail)})
	}

	containers, source, e := composeProject(ctx, m.from, model.ComposeTarget{Project: m.project})
	if e != nil {
		return e
	}
	if m.command, e = composeCommand(m.project, source); e != nil {
		return e
	}
	m.source, p.Folder = source, source.Dir
	first := source
	if withOverride(first) {
		first.Files = first.Files[:1]
	}
	if !plainSource(first) || len(source.EnvFiles) > 1 || len(source.EnvFiles) == 1 && source.EnvFiles[0] != path.Join(source.Dir, ".env") {
		problem("files", strings.Join(source.Files, ", "))
		return nil
	}
	if !ValidImportName(m.project) {
		problem("name", m.project)
		return nil
	}
	dir := path.Clean(source.Dir)
	out, e := m.from.command(`LC_ALL=C; export LC_ALL
echo '@arch'; uname -m; echo '@ids'; id -u; id -g; echo '@home'; printf '%s\n' "$HOME"
echo '@size'; du -sk ` + quote(dir) + ` 2>/dev/null | cut -f1
echo '@absolute'; cd ` + quote(dir) + ` && grep -lF -- ` + quote(dir+"/") + ` ` + quote(path.Base(source.Files[0])) + ` ` + strings.Join(overrideNames, " ") + ` .env 2>/dev/null
echo '@key'; [ -f "$HOME/.kumo/keys/"` + quote(m.project) + ` ] && echo yes
echo '@config'; ` + m.command + ` config --format json 2>/dev/null </dev/null | tr -d '\n'; echo
exit 0`)
	if e != nil {
		return e
	}
	here := sections(out)
	if json.Unmarshal([]byte(here["config"]), &m.config) != nil || len(m.config.Services) == 0 {
		return ErrCopyCompose
	}
	out, e = m.to.command(strings.Replace(moveThere, "PROJECT", quote(m.project), 1))
	if e != nil {
		return e
	}
	there := sections(out)
	m.home = strings.TrimSpace(there["home"])
	ids := append(strings.Fields(here["ids"]), strings.Fields(there["ids"])...)
	if len(ids) != 4 || !strings.HasPrefix(m.home, "/") {
		return ErrRemote
	}
	for i := range ids {
		if m.ids[i], e = strconv.Atoi(ids[i]); e != nil {
			return ErrRemote
		}
	}
	m.hasKey = strings.TrimSpace(here["key"]) == "yes"
	m.sameArch = strings.TrimSpace(here["arch"]) == strings.TrimSpace(there["arch"])
	if !m.sameArch {
		note("arch", strings.TrimSpace(here["arch"])+" → "+strings.TrimSpace(there["arch"]))
	}
	if home := strings.TrimSpace(here["home"]); dir == "/" || inDir(home, dir) {
		problem("home", dir) // it would carry everything the user has
	}
	if strings.TrimSpace(there["compose"]) == "" {
		problem("compose", "")
		return nil
	}
	d, e := newDocker(ctx, m.to.client)
	if e != nil {
		return e
	}
	taken, e := d.project(ctx, m.project)
	d.close()
	if e != nil {
		return e
	}
	if len(taken) > 0 || strings.TrimSpace(there["exists"]) == "yes" {
		problem("taken", m.project)
	}
	if files := strings.Fields(here["absolute"]); len(files) > 0 && dir != m.target() {
		problem("absolute", strings.Join(files, ", "))
	}
	m.services(there, dir, problem, note)
	if e = m.contents(ctx, containers, here, note); e != nil {
		return e
	}
	for _, l := range strings.Fields(there["free"]) {
		n, _ := strconv.ParseInt(l, 10, 64)
		if n *= 1024; p.Free == 0 || n < p.Free {
			p.Free = n
		}
	}
	if p.Free < p.Bytes+p.Bytes/10+(1<<30) {
		problem("space", "")
	}
	return nil
}

// services checks what the project asks of the machine where it runs.
func (m *mover) services(there map[string]string, dir string, problem, note func(string, string)) {
	p := &m.plan
	list := func(s string) map[string]bool {
		out := map[string]bool{}
		for _, x := range strings.Fields(there[s]) {
			out[x] = true
		}
		return out
	}
	busy, names, volumes, networks := list("busy"), list("names"), list("volumes"), list("networks")
	for n, s := range m.config.Services {
		p.Services = append(p.Services, n)
		for _, mode := range []string{s.NetworkMode, s.Pid, s.Ipc} {
			if strings.HasPrefix(mode, "container:") {
				problem("container", n+": "+mode)
			}
		}
		if s.ContainerName != "" && names[s.ContainerName] {
			problem("container_name", s.ContainerName)
		}
		for _, v := range s.Volumes {
			if v.Type == "bind" && !inDir(v.Source, dir) && !hostPath(v.Source, v.ReadOnly) {
				problem("bind", n+": "+v.Source)
			}
		}
		for _, x := range s.Ports {
			port := strings.Trim(fmt.Sprint(x.Published), "\"")
			if x.Published == nil || port == "" || port == "0" {
				continue
			}
			if x.Protocol == "" {
				x.Protocol = "tcp"
			}
			p.Ports = append(p.Ports, port+"/"+x.Protocol)
			if busy[x.Protocol+"/"+port] {
				problem("port", port+"/"+x.Protocol)
			}
		}
	}
	for _, group := range []map[string]struct{ File string }{m.config.Secrets, m.config.Configs} {
		for n, x := range group {
			if x.File != "" && !inDir(x.File, dir) {
				problem("bind", n+": "+x.File)
			}
		}
	}
	for _, v := range m.config.Volumes {
		p.Volumes = append(p.Volumes, v.Name)
		if v.Driver != "" && v.Driver != "local" || len(v.DriverOpts) > 0 {
			problem("volume_driver", v.Name)
		} else if volumes[v.Name] {
			problem("volume", v.Name)
		}
	}
	for _, n := range m.config.Networks {
		if n.External && !networks[n.Name] {
			note("network", n.Name)
		}
	}
	for _, l := range [][]string{p.Services, p.Volumes, p.Ports} {
		sort.Strings(l)
	}
	p.Ports = slices.Compact(p.Ports)
	sort.Slice(p.Problems, func(i, j int) bool {
		return p.Problems[i].Code+p.Problems[i].Detail < p.Problems[j].Code+p.Problems[j].Detail
	})
}

// contents finds the images in use and how much there is to carry.
func (m *mover) contents(ctx context.Context, containers []model.ProjectContainer, here map[string]string, note func(string, string)) error {
	p := &m.plan
	d, e := newDocker(ctx, m.from.client)
	if e != nil {
		return e
	}
	defer d.close()
	used := map[string]string{} // service to image
	declared := map[string]bool{}
	for _, v := range m.config.Volumes {
		declared[v.Name] = true
	}
	for _, c := range containers {
		if c.OneOff {
			continue
		}
		var raw struct {
			Image      string
			HostConfig struct{ RestartPolicy struct{ Name string } }
			Mounts     []struct{ Type, Name, Destination string }
		}
		if e := d.json(ctx, d.api+"/containers/"+c.ID+"/json", &raw); e != nil {
			return e
		}
		used[c.Service] = raw.Image
		if raw.HostConfig.RestartPolicy.Name == "always" {
			m.always = append(m.always, c.ID)
		}
		if c.State.Running && !slices.Contains(p.Running, c.Service) {
			p.Running = append(p.Running, c.Service)
		}
		for _, x := range raw.Mounts {
			if x.Type == "volume" && !declared[x.Name] {
				note("anonymous", c.Service+": "+x.Destination)
			}
		}
	}
	sort.Strings(p.Running)
	m.running = p.Running
	for _, n := range p.Services {
		s := m.config.Services[n]
		name := s.Image
		if name == "" {
			name = m.project + "-" + n
		}
		if slices.ContainsFunc(m.images, func(i moveImage) bool { return i.Name == name }) {
			continue
		}
		var raw struct {
			ID          string `json:"Id"`
			Size        int64
			RepoDigests []string
		}
		id := used[n]
		if id == "" {
			id = name
		}
		if e := d.json(ctx, d.api+"/images/"+strings.ReplaceAll(id, "?", "")+"/json", &raw); e != nil {
			continue // not here: the other server downloads or builds it
		}
		i := moveImage{Name: name, ID: raw.ID, Size: raw.Size}
		if s.Build == nil && len(raw.RepoDigests) > 0 {
			i.Digest = raw.RepoDigests[0]
			repository, _, _ := strings.Cut(name, "@")
			if at := strings.LastIndex(repository, ":"); at > strings.LastIndex(repository, "/") {
				repository = repository[:at]
			}
			for _, x := range raw.RepoDigests {
				if strings.HasPrefix(x, repository+"@") {
					i.Digest = x
				}
			}
		} else if !m.sameArch {
			if s.Build == nil {
				p.Problems = append(p.Problems, model.MoveNote{Code: "image_arch", Detail: name})
			}
			continue // built again there
		} else {
			p.Bytes += raw.Size
		}
		m.images = append(m.images, i)
	}
	kb, _ := strconv.ParseInt(strings.TrimSpace(here["size"]), 10, 64)
	p.Bytes += kb * 1024
	if len(p.Volumes) > 0 {
		sizes, e := d.volumeSizes(ctx)
		if e != nil {
			return e
		}
		for _, v := range p.Volumes {
			p.Bytes += max(0, sizes[v])
		}
	}
	return nil
}

// counter tells how much went through, from time to time.
type counter struct {
	n, told int64
	last    time.Time
	tell    func(int64)
}

func (c *counter) Write(p []byte) (int, error) {
	c.n += int64(len(p))
	if time.Since(c.last) > 10*time.Second {
		c.last = time.Now()
		c.tell(c.n)
	}
	return len(p), nil
}

// relay runs one script in each server and passes the output of the first to
// the second. Both must end well.
func (m *mover) relay(ctx context.Context, read, write string, change func(io.Reader, io.Writer) error) error {
	a, e := m.from.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer a.Close()
	b, e := m.to.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer b.Close()
	out, e := a.StdoutPipe()
	if e != nil {
		return ErrRemote
	}
	in, e := b.StdinPipe()
	if e != nil {
		return ErrRemote
	}
	defer context.AfterFunc(ctx, func() { a.Close(); b.Close() })()
	said := &tail{}
	b.Stderr, a.Stderr = said, said
	if b.Start(write) != nil || a.Start(read) != nil {
		return ErrRemote
	}
	source := io.TeeReader(out, &counter{last: time.Now(), tell: func(n int64) { m.say("  … %d MB", n>>20) }})
	if change == nil {
		change = func(r io.Reader, w io.Writer) error { _, e := io.Copy(w, r); return e }
	}
	e = change(source, in)
	if e == nil {
		_, e = io.Copy(io.Discard, source)
	}
	if e == nil {
		e = a.Wait() // before closing the other side, which takes an end for good
	}
	if e != nil {
		b.Close()
	} else {
		in.Close()
		e = b.Wait()
	}
	if e != nil {
		if text := said.String(); text != "" {
			m.say("  %s", text)
		}
		return errMoveData
	}
	return nil
}

// tail keeps the end of a few messages of error.
type tail struct{ b []byte }

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	t.b = t.b[max(0, len(t.b)-600):]
	return len(p), nil
}
func (t *tail) String() string { return cleanReason(string(t.b)) }

// zipped compresses the output of a command and keeps its failure, which a
// pipe would hide.
func zipped(command string) string {
	return `f=$(mktemp) || exit 1; { ` + command + `; echo $? >"$f"; } | gzip -1; c=$(cat "$f"); rm -f "$f"; exit "${c:-1}"`
}

// holder makes a container that never starts, only to reach a folder or a
// volume with Docker's own permissions.
func holder(image, mount string) string {
	return `h=$(docker create --network none -v ` + quote(mount) + ` ` + quote(image) + ` x) || exit 1
trap 'docker rm -v "$h" >/dev/null 2>&1' EXIT
`
}

func (m *mover) bring(ctx context.Context) error {
	for _, i := range m.images {
		m.say("· %s", i.Name)
		if out, e := m.to.command(`docker image inspect ` + quote(i.Name) + ` >/dev/null 2>&1 && echo have; exit 0`); e != nil {
			return e
		} else if strings.TrimSpace(out) == "have" {
			continue // other projects may use it: it is not replaced
		}
		if i.Digest != "" {
			get := `docker pull -q ` + quote(i.Digest) + ` 2>&1`
			if !strings.Contains(i.Name, "@") {
				get += ` && docker tag ` + quote(i.Digest) + ` ` + quote(i.Name)
			}
			code, e := m.to.follow(ctx, get+`; echo "@exit $?"`, m.out)
			if e != nil {
				return e
			}
			if code == 0 {
				continue
			}
			if !m.sameArch {
				return errMoveData
			}
		}
		e := m.relay(ctx, zipped(`n=`+quote(i.Name)+`; [ "$(docker image inspect -f '{{.Id}}' "$n" 2>/dev/null)" = `+quote(i.ID)+` ] || n=`+quote(i.ID)+`; docker save "$n"`),
			`docker load >/dev/null && { docker image inspect `+quote(i.Name)+` >/dev/null 2>&1 || docker tag `+quote(i.ID)+` `+quote(i.Name)+`; }`, nil)
		if e != nil {
			return e
		}
	}
	return nil
}

// owners keeps the files as they were, but the ones of the SSH user pass to the
// SSH user of the other server. Data of the containers keeps its numbers.
func (m *mover) owners(r io.Reader, w io.Writer) error {
	data := []string{}
	for _, s := range m.config.Services {
		for _, v := range s.Volumes {
			if v.Type == "bind" && !v.ReadOnly {
				data = append(data, strings.TrimPrefix(strings.TrimPrefix(v.Source, path.Clean(m.source.Dir)), "/"))
			}
		}
	}
	z, e := gzip.NewReader(r)
	if e != nil {
		return e
	}
	in := tar.NewReader(z)
	zip, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	out := tar.NewWriter(zip)
	for {
		h, e := in.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
		name := strings.Trim(strings.TrimPrefix(path.Clean(h.Name), moveMount), "/")
		if !slices.ContainsFunc(data, func(d string) bool { return d != "" && inDir(name, d) }) {
			if h.Uid == m.ids[0] || name == "" {
				h.Uid = m.ids[2]
			}
			if h.Gid == m.ids[1] || name == "" {
				h.Gid = m.ids[3]
			}
		}
		h.Uname, h.Gname = "", ""
		longNames(h)
		if e = out.WriteHeader(h); e != nil {
			return e
		}
		if _, e = io.Copy(out, in); e != nil {
			return e
		}
	}
	if _, e = io.Copy(io.Discard, z); e != nil {
		return e
	}
	return errors.Join(out.Close(), zip.Close())
}

// image gives one that exists in the server, for the holders.
func (m *mover) image(c *connection) (string, error) {
	options := ""
	for _, i := range m.images {
		options += " " + quote(i.Name) + " " + quote(i.ID)
	}
	out, e := c.command(`for i in` + options + `; do docker image inspect "$i" >/dev/null 2>&1 && { printf '%s\n' "$i"; exit 0; }; done; docker pull -q busybox:stable >/dev/null 2>&1 && echo busybox:stable; exit 0`)
	if out = strings.TrimSpace(out); e == nil && out == "" {
		e = errMoveData
	}
	return out, e
}

func (m *mover) folder(ctx context.Context) error {
	out, e := m.to.command(`umask 077; mkdir -p "$HOME/kumo" && p=$(mktemp -d "$HOME/kumo/.import-XXXXXX") && mkdir "$p/files" && basename "$p"; exit 0`)
	if m.part = strings.TrimSpace(out); e != nil || !partName.MatchString(m.part) {
		m.part = ""
		return errors.Join(e, errMoveData)
	}
	a, e := m.image(m.from)
	if e != nil {
		return e
	}
	b, e := m.image(m.to)
	if e != nil {
		return e
	}
	e = m.relay(ctx, holder(a, path.Clean(m.source.Dir)+":/"+moveMount+":ro")+zipped(`docker cp "$h:/`+moveMount+`" -`),
		holder(b, m.home+"/kumo/"+m.part+"/files:/"+moveMount)+`gunzip | docker cp - "$h:/"`, m.owners)
	if e != nil {
		return e
	}
	key := ""
	if m.hasKey { // the one that reads its repository
		e = m.relay(ctx, `cat "$HOME/.kumo/keys/"`+quote(m.project), `umask 077; mkdir -p "$HOME/.kumo/keys"; n="$HOME/.kumo/keys/"`+quote(m.project)+`; [ -e "$n" ] && cat >/dev/null || cat >"$n"`, nil)
		if e != nil {
			return e
		}
	}
	out, e = m.to.command(key + `f="$HOME/kumo/"` + quote(m.project) + `; [ ! -e "$f" ] && mv "$HOME/kumo/` + m.part + `/files" "$f" && rmdir "$HOME/kumo/` + m.part + `" && echo done; exit 0`)
	if e != nil || strings.TrimSpace(out) != "done" {
		return errors.Join(e, errMoveData)
	}
	m.placed = true
	return nil
}

func (m *mover) there() string {
	file := path.Base(m.source.Files[0])
	source := model.ComposeSource{Dir: m.target(), Files: []string{m.target() + "/" + file}}
	if len(m.source.Files) == 2 {
		source.Files = append(source.Files, m.target()+"/"+path.Base(m.source.Files[1]))
	}
	command, _ := composeCommand(m.project, source)
	return command
}

func (m *mover) volumes(ctx context.Context) error {
	a, e := m.image(m.from)
	if e != nil {
		return e
	}
	b, e := m.image(m.to)
	if e != nil {
		return e
	}
	for key, v := range m.config.Volumes {
		m.say("· %s", v.Name)
		labels := ""
		if !v.External {
			labels = ` --label ` + quote(labelProject+"="+m.project) + ` --label ` + quote("com.docker.compose.volume="+key)
		}
		out, e := m.to.command(`docker volume inspect ` + quote(v.Name) + ` >/dev/null 2>&1 && { echo taken; exit 0; }; docker volume create` + labels + ` ` + quote(v.Name) + ` >/dev/null && echo made; exit 0`)
		if e != nil || strings.TrimSpace(out) != "made" {
			return errors.Join(e, errMoveData)
		}
		m.made = append(m.made, v.Name)
		out, e = m.from.command(`docker volume inspect ` + quote(v.Name) + ` >/dev/null 2>&1 && echo have; exit 0`)
		if e != nil {
			return e
		}
		if strings.TrimSpace(out) != "have" {
			continue // the project never ran
		}
		e = m.relay(ctx, holder(a, v.Name+":/"+moveMount+":ro")+zipped(`docker cp "$h:/`+moveMount+`" -`),
			holder(b, v.Name+":/"+moveMount)+`gunzip | docker cp - "$h:/"`, nil)
		if e != nil {
			return e
		}
	}
	return nil
}

func (m *mover) list(names []string) string {
	s := ""
	for _, n := range names {
		s += " " + quote(n)
	}
	return s
}

const moveWatch = `"$HOME/.kumo/moving-"`

// stop leaves a watchman in the original server: if Kumo stops giving signs of
// life, the project starts again by itself.
func (m *mover) stop(ctx context.Context) error {
	start := m.command + " start" + m.list(m.running)
	watch := `while sleep 20; do [ -f "$1" ] || exit 0; [ -n "$(find "$1" -mmin +3)" ] || continue; rm -f "$1"; ` + start + ` </dev/null >/dev/null 2>&1; exit 0; done`
	code, e := m.from.follow(ctx, `LC_ALL=C; export LC_ALL; w=`+moveWatch+quote(m.project)+`; mkdir -p "$HOME/.kumo" && : >"$w" || { echo '@exit 1'; exit 0; }
s=$(command -v setsid || command -v nohup); $s sh -c `+quote(watch)+` kumo "$w" </dev/null >/dev/null 2>&1 &
`+m.command+` stop`+m.list(m.running)+` </dev/null 2>&1; echo "@exit $?"`, m.out)
	if e == nil && code != 0 {
		e = errMoveData
	}
	return e
}

// alive keeps the watchman quiet while ctx lasts.
func (m *mover) alive(ctx context.Context) {
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			// Without creating it again: gone means that the project started.
			m.from.command(`w=` + moveWatch + quote(m.project) + `; touch -c "$w"; exit 0`)
		}
	}
}

func (m *mover) start(ctx context.Context) error {
	networks := ""
	for _, n := range m.config.Networks {
		if n.External {
			networks += `docker network inspect ` + quote(n.Name) + ` >/dev/null 2>&1 || docker network create ` + quote(n.Name) + ` >/dev/null 2>&1; `
		}
	}
	how := " up -d"
	if len(m.running) == 0 {
		how = " up --no-start"
	}
	m.up = true
	code, e := m.to.follow(ctx, `LC_ALL=C; export LC_ALL; `+networks+m.there()+how+` </dev/null 2>&1; echo "@exit $?"`, m.out)
	if e == nil && code != 0 {
		e = errMoveStart
	}
	return e
}

// works waits for the containers of the copy, and tells whether they run.
func (m *mover) works(ctx context.Context) error {
	if len(m.running) == 0 {
		return nil
	}
	d, e := newDocker(ctx, m.to.client)
	if e != nil {
		return e
	}
	defer d.close()
	steady := 0
	for range 60 { // five minutes
		if e := pause(ctx, 5*time.Second); e != nil {
			return e
		}
		list, e := d.project(ctx, m.project)
		if e != nil {
			return e
		}
		starting, up := false, 0
		for _, c := range list {
			s := c.State
			switch {
			case s.Restarting || s.Status == "exited" && s.ExitCode != 0 || s.Status == "dead" || s.Health == "unhealthy":
				m.say("✗ %s: %s %s", s.Name, s.Status, s.Health)
				return errMoveStart
			case s.Running:
				up++
			}
			starting = starting || s.Health == "starting" || s.Status == "created"
		}
		if steady++; starting || up == 0 {
			steady = 0
		}
		if steady == 2 {
			return nil
		}
	}
	m.say("✗ it did not become healthy in time")
	return errMoveStart
}

// again opens a new connection when the one in use may be what failed.
func again(c **connection, s model.Server, key []byte) bool {
	for i := range 4 {
		next, e := connect(context.Background(), s, key) // the dialing has its own limit
		if e == nil {
			(*c).Close()
			*c = next
			return true
		}
		time.Sleep(time.Duration(i+1) * 5 * time.Second)
	}
	return false
}

// undo removes only what this move made in the other server.
func (m *mover) undo() bool {
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	script := "ok=1\n"
	if m.up {
		script += m.there() + ` down -v --remove-orphans </dev/null 2>&1 || ok=
`
	}
	for _, v := range m.made {
		script += `docker volume inspect ` + quote(v) + ` >/dev/null 2>&1 && { docker volume rm ` + quote(v) + ` >/dev/null 2>&1 || ok=; }
`
	}
	for _, d := range []struct {
		have bool
		path string
	}{{m.placed, m.project}, {m.part != "", m.part}} {
		if d.have {
			script += `d="$HOME/kumo/"` + quote(d.path) + `; [ ! -e "$d" ] || rm -rf -- "$d" 2>/dev/null || sudo -n rm -rf -- "$d" 2>/dev/null || { ok=; echo "left: $d"; }
`
		}
	}
	out := m.out
	code, e := m.to.follow(ctx, script+`[ "$ok" ]; echo "@exit $?"`, out)
	return e == nil && code == 0
}

// back starts the original again.
func (m *mover) back() bool {
	if len(m.running) == 0 {
		return true
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Minute)
	defer stop()
	code, e := m.from.follow(ctx, m.command+` start`+m.list(m.running)+` </dev/null 2>&1; c=$?; rm -f `+moveWatch+quote(m.project)+`; echo "@exit $c"`, m.out)
	return e == nil && code == 0
}

// MoveProject carries a project to another server. With keep, the original goes
// on working there too. The answer is one of the Move results of the model.
func (r SSH) MoveProject(ctx context.Context, from, to model.Server, fromKey, toKey []byte, project string, keep bool, out io.Writer) (string, error) {
	if !from.Control || !to.Control {
		return model.MoveRefused, errors.New("change not allowed")
	}
	m, e := r.openMove(ctx, from, to, fromKey, toKey, project, out)
	if e != nil {
		return model.MoveRefused, e
	}
	defer m.close()
	if len(m.plan.Problems) > 0 {
		for _, x := range m.plan.Problems {
			m.say("✗ %s %s", x.Code, x.Detail)
		}
		return model.MoveRefused, nil
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go keepAlive(ctx, m.from)
	go keepAlive(ctx, m.to)
	stopped := false
	steps := []struct {
		title string
		run   func(context.Context) error
	}{
		{"1/6 Images", m.bring},
		{"2/6 Stopping the original", func(ctx context.Context) error {
			if len(m.running) == 0 {
				return nil
			}
			stopped = true
			life, rest := context.WithCancel(ctx)
			m.rest = rest
			go m.alive(life)
			return m.stop(ctx)
		}},
		{"3/6 Folder", m.folder},
		{"4/6 Volumes", m.volumes},
		{"5/6 Starting in the new server", m.start},
		{"6/6 Checking", m.works},
	}
	for _, s := range steps {
		m.say("\n=== %s", s.title)
		if e = s.run(ctx); e == nil {
			continue
		}
		m.say("\n=== It did not work (%v). Going back.", e)
		// First the original, so it is down for as little as possible.
		if m.rest(); stopped && !m.back() && !(again(&m.from, from, fromKey) && m.back()) {
			m.undo()
			return model.MoveStopped, e
		}
		clean := m.undo() || again(&m.to, to, toKey) && m.undo()
		if !clean {
			return model.MoveLeft, e
		}
		return model.MoveUndone, e
	}
	if !stopped {
		return model.MoveDone, nil
	}
	m.rest()
	if keep {
		m.say("\n=== Starting the original again")
		if !m.back() {
			return model.MoveBoth, nil
		}
		return model.MoveCopied, nil
	}
	// Gone means that the watchman already started the original.
	end := `w=` + moveWatch + quote(project) + `; if [ -f "$w" ]; then rm -f "$w"; echo quiet; fi; `
	if len(m.always) > 0 {
		end += `docker update --restart=no` + m.list(m.always) + ` >/dev/null 2>&1; `
	}
	text, e := m.from.command(end + `exit 0`)
	if e != nil || strings.TrimSpace(text) != "quiet" {
		return model.MoveBoth, nil
	}
	return model.MoveDone, nil
}
