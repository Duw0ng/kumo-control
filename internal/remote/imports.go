package remote

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

const (
	MaxArchive  = 512 << 20
	maxUnpacked = 2 << 30
	maxFiles    = 50000
)

var (
	ErrImportName    = errors.New("invalid project name")
	ErrImportExists  = errors.New("a project folder with that name already exists")
	ErrImportURL     = errors.New("only public https repositories")
	ErrImportArchive = errors.New("not a readable zip or tar archive")
	ErrImportLimit   = errors.New("archive too large")
	ErrImportMissing = errors.New("project folder not found")

	branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,199}$`)
	importName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
)

func ValidImportName(n string) bool { return importName.MatchString(n) }

// GitURL accepts public repositories only: a token inside the address would
// end up in the server's files, the job output and the audit log.
func GitURL(raw string) (string, error) {
	u, e := url.Parse(strings.TrimSpace(raw))
	if e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(raw) > 1000 || strings.Trim(u.Path, "/") == "" || strings.ContainsAny(raw, "\r\n\x00") {
		return "", ErrImportURL
	}
	return u.String(), nil
}

// cloneScript works in a temporary folder and renames it when complete, so a
// failed clone never looks like a project.
func cloneScript(name, address, branch string) string {
	option := ""
	if branch != "" {
		option = " --branch " + quote(branch)
	}
	return "{ " + newFolder(name) + `
command -v git >/dev/null 2>&1 || { echo 'git is not installed on this server'; echo '@exit 127'; exit 0; }
` + gitAccess(name) + `git clone --depth 1` + option + ` -- ` + quote(address) + ` "$part/files" </dev/null 2>&1; code=$?
if [ "$code" = 0 ]; then mv "$part/files" "$final" || code=1; fi
rm -rf -- "$part"; echo "@exit $code"; } | ` + keepGoing
}

func newFolder(name string) string {
	return `LC_ALL=C; export LC_ALL; [ -n "$HOME" ] || exit 1
final="$HOME/kumo/"` + quote(name) + `
[ -e "$final" ] && { echo '@exists'; echo '@exit 17'; exit 0; }
mkdir -p "$HOME/kumo" && part=$(mktemp -d "$HOME/kumo/.import-XXXXXX") || { echo '@exit 1'; exit 0; }`
}

// CreateProject unpacks a tar stream into a new project folder.
func (SSH) CreateProject(ctx context.Context, s model.Server, key []byte, name string, write func(*tar.Writer) error) error {
	if !s.Terminal {
		return errors.New("terminal and files disabled")
	}
	if !ValidImportName(name) {
		return ErrImportName
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	if nameTaken(ctx, c, name) {
		return ErrImportExists
	}
	go keepAlive(ctx, c)
	session, e := c.client.NewSession()
	if e != nil {
		return ErrRemote
	}
	defer session.Close()
	in, e := session.StdinPipe()
	if e != nil {
		return ErrRemote
	}
	out := &capped{max: 4096}
	session.Stdout, session.Stderr = out, io.Discard
	if e = session.Start(newFolder(name) + `
mkdir "$part/files" && tar -xzf - -C "$part/files" && [ -e "$part/files/.kumo-complete" ] && rm -f "$part/files/.kumo-complete" && mv "$part/files" "$final"; code=$?
rm -rf -- "$part"; echo "@exit $code"`); e != nil {
		return ErrRemote
	}
	zipped := gzip.NewWriter(in)
	pack := tar.NewWriter(zipped)
	failure := write(pack)
	if failure == nil {
		// The last entry: without it the server discards what it received.
		failure = pack.WriteHeader(&tar.Header{Name: ".kumo-complete", Mode: 0o600, Typeflag: tar.TypeReg, ModTime: time.Now()})
	}
	for _, close := range []func() error{pack.Close, zipped.Close, in.Close} {
		if e := close(); failure == nil {
			failure = e
		}
	}
	waited := session.Wait()
	text := out.String()
	switch {
	case strings.Contains(text, "@exists"):
		return ErrImportExists
	case errors.Is(failure, ErrImportArchive) || errors.Is(failure, ErrImportLimit):
		return failure
	case ctx.Err() != nil:
		return ErrTimeout
	case failure == nil && waited == nil && strings.Contains(text, "@exit 0"):
		return nil
	}
	return ErrFileIncomplete
}

// nameTaken: importing over the name of a running project would later act on
// that project's containers.
func nameTaken(ctx context.Context, c *connection, name string) bool {
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return false // nothing runs there
	}
	defer d.close()
	list, e := d.project(ctx, name)
	return e != nil || len(list) > 0
}

// entry is one file of an archive, whatever its format.
type entry struct {
	name string
	mode fs.FileMode
	size int64
	open func() (io.ReadCloser, error)
}

// PackFiles writes small files made by Kumo or typed by the administrator.
func PackFiles(files map[string]string) func(*tar.Writer) error {
	return func(w *tar.Writer) error {
		names := []string{}
		for n := range files {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			mode := int64(0o644)
			if Sensitive("/" + n) {
				mode = 0o600
			}
			if e := w.WriteHeader(&tar.Header{Name: n, Mode: mode, Size: int64(len(files[n])), Typeflag: tar.TypeReg, ModTime: time.Now()}); e != nil {
				return e
			}
			if _, e := io.WriteString(w, files[n]); e != nil {
				return e
			}
		}
		return nil
	}
}

// PackArchive rewrites a zip, tar or tar.gz as a clean tar: only folders and
// ordinary files, with paths that stay inside the project.
func PackArchive(f io.ReaderAt, size int64) (func(*tar.Writer) error, error) {
	head := make([]byte, 4)
	if n, _ := f.ReadAt(head, 0); n < 4 {
		return nil, ErrImportArchive
	}
	whole := func() io.Reader { return io.NewSectionReader(f, 0, size) }
	var each func(func(entry) error) error
	if bytes.HasPrefix(head, []byte("PK")) {
		z, e := zip.NewReader(f, size)
		if e != nil {
			return nil, ErrImportArchive
		}
		each = func(use func(entry) error) error {
			for _, x := range z.File {
				if e := use(entry{x.Name, x.Mode(), int64(x.UncompressedSize64), x.Open}); e != nil {
					return e
				}
			}
			return nil
		}
	} else {
		each = func(use func(entry) error) error {
			r := whole()
			if head[0] == 0x1f && head[1] == 0x8b {
				g, e := gzip.NewReader(r)
				if e != nil {
					return ErrImportArchive
				}
				r = io.LimitReader(g, maxUnpacked+1<<20)
			}
			t := tar.NewReader(r)
			for {
				h, e := t.Next()
				if e == io.EOF {
					return nil
				}
				if e != nil {
					return ErrImportArchive
				}
				if h.Typeflag != tar.TypeReg && h.Typeflag != tar.TypeDir {
					continue
				}
				if e = use(entry{h.Name, h.FileInfo().Mode(), h.Size, func() (io.ReadCloser, error) { return io.NopCloser(t), nil }}); e != nil {
					return e
				}
			}
		}
	}
	// First pass: check everything and find a single top folder to drop.
	top, single, count, total := "", true, 0, int64(0)
	e := each(func(x entry) error {
		name, ok := insidePath(x.name)
		if !ok {
			return ErrImportArchive
		}
		if name == "" || !x.mode.IsRegular() && !x.mode.IsDir() {
			return nil
		}
		if count++; count > maxFiles {
			return ErrImportLimit
		}
		if total += x.size; x.size < 0 || total > maxUnpacked {
			return ErrImportLimit
		}
		first, _, nested := strings.Cut(name, "/")
		if !nested && !x.mode.IsDir() || top != "" && first != top {
			single = false
		}
		top = first
		return nil
	})
	if e != nil {
		return nil, e
	}
	if count == 0 {
		return nil, ErrImportArchive
	}
	return func(w *tar.Writer) error {
		return each(func(x entry) error {
			name, _ := insidePath(x.name)
			if single {
				name = strings.TrimPrefix(strings.TrimPrefix(name, top), "/")
			}
			if name == "" || name == ".kumo-complete" || !x.mode.IsRegular() && !x.mode.IsDir() {
				return nil // links and devices are left out
			}
			h := &tar.Header{Name: name, ModTime: time.Now(), Mode: 0o644, Typeflag: tar.TypeReg, Size: x.size}
			if x.mode.IsDir() {
				h.Name, h.Mode, h.Typeflag, h.Size = name+"/", 0o755, tar.TypeDir, 0
			} else if x.mode.Perm()&0o111 != 0 || strings.HasSuffix(name, ".sh") {
				h.Mode = 0o755 // archives made on Windows lose this
			} else if Sensitive("/" + name) {
				h.Mode = 0o600
			}
			if e := w.WriteHeader(h); e != nil {
				return e
			}
			if h.Typeflag == tar.TypeDir {
				return nil
			}
			r, e := x.open()
			if e != nil {
				return ErrImportArchive
			}
			defer r.Close()
			if n, e := io.CopyN(w, r, x.size); e != nil {
				if n < x.size && (errors.Is(e, io.EOF) || errors.Is(e, zip.ErrChecksum) || errors.Is(e, io.ErrUnexpectedEOF)) {
					return ErrImportArchive
				}
				return e
			}
			return nil
		})
	}, nil
}

func insidePath(name string) (string, bool) {
	name = strings.ReplaceAll(name, `\`, "/")
	if strings.HasPrefix(name, "/") || strings.ContainsAny(name, "\x00\r\n") || len(name) > 1000 || strings.Contains("/"+name+"/", "/../") || len(name) > 1 && name[1] == ':' {
		return "", false
	}
	name = path.Clean(name)
	if name == "." {
		name = ""
	}
	return name, true
}

// RunClone downloads a repository into a new project folder.
func (SSH) RunClone(ctx context.Context, s model.Server, key []byte, name, address, branch string, out io.Writer) (int, error) {
	address, e := GitAddress(address, false)
	if e != nil || !ValidImportName(name) || branch != "" && !branchName.MatchString(branch) || !s.Terminal {
		return 0, ErrImportURL
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return 0, e
	}
	defer c.Close()
	if nameTaken(ctx, c, name) {
		return 0, ErrImportExists
	}
	return c.follow(ctx, cloneScript(name, address, branch), out)
}

// follow runs a script that ends by printing "@exit CODE".
func (c *connection) follow(ctx context.Context, script string, out io.Writer) (int, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go keepAlive(ctx, c)
	session, e := c.client.NewSession()
	if e != nil {
		return 0, ErrRemote
	}
	defer session.Close()
	exit := &exitReader{out: out}
	session.Stdout = exit
	if e = session.Run(script); e != nil {
		var ended *ssh.ExitError
		if ctx.Err() != nil || !errors.As(e, &ended) {
			return 0, ErrInterrupted
		}
	}
	code, ok := exit.code()
	if !ok {
		return 0, ErrInterrupted
	}
	return code, nil
}

const inspectScript = `LC_ALL=C; export LC_ALL
d="$HOME/kumo/"%s; [ -d "$d" ] || { echo '@missing'; exit 0; }
cd "$d" || exit 1; printf '@dir %%s\n' "$PWD"
if [ -d .git ] && command -v git >/dev/null 2>&1; then
printf '@git %%s\n' "$(git config --get remote.origin.url)"; printf '@branch %%s\n' "$(git rev-parse --abbrev-ref HEAD 2>/dev/null)"; printf '@commit %%s\n' "$(git log -1 --format='%%h %%cI' 2>/dev/null)"; fi
command -v ss >/dev/null 2>&1 && printf '@busy %%s\n' "$(ss -H -tln 2>/dev/null | awk '{print $4}' | sed 's/.*://' | sort -un | tr '\n' ' ')"
echo '@files'; find . -maxdepth 3 \( -name node_modules -o -name .git \) -prune -o -type f -print 2>/dev/null | head -n 3000
for f in package.json requirements.txt pyproject.toml Dockerfile go.mod; do [ -f "$f" ] && { printf '@content %%s\n' "$f"; head -c 20000 "$f"; echo; }; done; exit 0`

// InspectProject looks at an imported folder and proposes how to run it.
func (SSH) InspectProject(ctx context.Context, s model.Server, key []byte, name string) (model.Imported, error) {
	var none model.Imported
	if !ValidImportName(name) {
		return none, ErrImportName
	}
	if !s.Terminal {
		return none, errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return none, e
	}
	defer c.Close()
	out, e := c.command(strings.Replace(strings.ReplaceAll(inspectScript, "%%", "%"), "%s", quote(name), 1))
	if e != nil {
		return none, e
	}
	return parseImported(name, out)
}

// ListProjects returns the names of the folders in ~/kumo.
func (SSH) ListProjects(ctx context.Context, s model.Server, key []byte) ([]string, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	out, e := c.command(`cd "$HOME/kumo" 2>/dev/null || exit 0; for d in */; do [ -d "$d" ] && printf '%s\n' "${d%/}"; done; exit 0`)
	list := []string{}
	for _, n := range strings.Split(out, "\n") {
		if ValidImportName(n) {
			list = append(list, n)
		}
	}
	return list, e
}

var composeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

func parseImported(name, out string) (model.Imported, error) {
	p := model.Imported{Name: name, Kind: "unknown", Compose: []string{}, Env: []string{}, Propose: []model.GeneratedFile{}, Notes: []string{}}
	if strings.Contains(out, "@missing\n") {
		return p, ErrImportMissing
	}
	files, busy, contents, section := []string{}, []string{}, map[string]string{}, ""
	for _, line := range strings.Split(out, "\n") {
		mark, value, _ := strings.Cut(line, " ")
		switch {
		case section == "" && mark == "@dir":
			p.Dir = value
		case section == "" && mark == "@git":
			if clean, e := GitAddress(value, false); e == nil {
				p.Git = clean
			}
		case section == "" && mark == "@branch":
			p.Branch = cleanReason(value)
		case section == "" && mark == "@commit":
			p.Commit = cleanReason(value)
		case section == "" && mark == "@busy":
			busy = strings.Fields(value)
		case line == "@files":
			section = "@"
		case mark == "@content" && slices.Contains([]string{"package.json", "requirements.txt", "pyproject.toml", "Dockerfile", "go.mod"}, value):
			section = value
		case section == "@" && strings.HasPrefix(line, "./"):
			files = append(files, line[2:])
		case section != "" && section != "@":
			contents[section] += line + "\n"
		}
	}
	if p.Dir == "" {
		return p, ErrRemote
	}
	sort.SliceStable(files, func(i, j int) bool {
		a, b := strings.Count(files[i], "/"), strings.Count(files[j], "/")
		return a < b || a == b && files[i] < files[j]
	})
	for _, f := range files {
		base := path.Base(f)
		if slices.Contains(composeNames, base) && len(p.Compose) < 50 {
			p.Compose = append(p.Compose, f)
		}
		if lower := strings.ToLower(base); strings.HasPrefix(lower, ".env.") && (strings.Contains(lower, "example") || strings.Contains(lower, "sample") || strings.Contains(lower, "template") || strings.Contains(lower, "dist")) && len(p.Env) < 20 {
			p.Env = append(p.Env, f)
		}
	}
	if len(p.Compose) > 0 {
		p.Kind = "compose"
		return p, nil
	}
	p.Kind, p.Propose, p.Notes = proposal(name, files, contents, busy)
	return p, nil
}
