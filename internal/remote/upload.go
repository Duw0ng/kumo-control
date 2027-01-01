package remote

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrUploadCompose = errors.New("the archive has a Compose file with another name")
	ErrUploadGone    = errors.New("that upload is no longer on the server")

	uploadID = regexp.MustCompile(`^[A-Za-z0-9]{6,20}$`)
)

func ValidUpload(id string) bool { return uploadID.MatchString(id) }

// send unpacks a tar stream on the server. The script decides where; it has to
// look for .kumo-complete, the last entry, to know that everything arrived.
func (c *connection) send(ctx context.Context, script string, write func(*tar.Writer) error) (string, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	go keepAlive(ctx, c)
	session, e := c.client.NewSession()
	if e != nil {
		return "", ErrRemote
	}
	defer session.Close()
	in, e := session.StdinPipe()
	if e != nil {
		return "", ErrRemote
	}
	out := &capped{max: 256 * 1024}
	session.Stdout, session.Stderr = out, io.Discard
	if e = session.Start(script); e != nil {
		return "", ErrRemote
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
	case errors.Is(failure, ErrImportArchive) || errors.Is(failure, ErrImportLimit):
		return text, failure
	case ctx.Err() != nil:
		return text, ErrTimeout
	case failure == nil && waited == nil && strings.Contains(text, "@exit 0"):
		return text, nil
	}
	return text, ErrFileIncomplete
}

func uploadFolder(project string) string { return `u="$HOME/.kumo/uploads/"` + quote(project) + "\n" }

// fileList is the fingerprint and the name of every file under a folder.
const fileList = `find . -type f -print0 | sort -z | xargs -0 -r sha256sum`

// uploadStart sets d, the project folder in ~/kumo, and src, its Compose file
// inside it.
func uploadStart(project string, s model.ComposeSource) string {
	return `LC_ALL=C; export LC_ALL; umask 022
` + uploadFolder(project) + `f=` + quote(s.Files[0]) + `; k=$(cd "$HOME" && pwd)/kumo
case "$f" in "$HOME/kumo/"*/*) f=${f#"$HOME/kumo/"};; "$k/"*/*) f=${f#"$k/"};; *) echo '@outside'; exit 0;; esac
d="$HOME/kumo/${f%%/*}"; src="./${f#*/}"; [ -d "$d" ] && [ ! -L "$d" ] || { echo '@outside'; exit 0; }
`
}

// compareUpload writes what would change into lists, next to the new files.
//
// What already is on the server wins for settings, keys, database files and the
// network that Kumo added. A file is only removed when the previous upload
// brought it and nobody touched it since.
const compareUpload = `compare() {
(cd "$n/files" && ` + fileList + `) > "$n/new" || return 1
if [ -f "$u/last" ]; then cat "$u/last"; fi > "$n/last"
cat "$n/new" "$n/last" | cut -c67- | sort -u | tr '\n' '\0' | (cd "$d" && xargs -0 -r sha256sum 2>/dev/null) > "$n/now"
ov=; for x in compose.override.yaml compose.override.yml docker-compose.override.yaml docker-compose.override.yml; do
x="${src%/*}/$x"; [ -f "$d/$x" ] && head -n 1 -- "$d/$x" | grep -qE '^# kumo:' && ov="$x"; done
for x in add change del kept edited; do : > "$n/$x" || return 1; done
N="$n" SRC="$src" OV="$ov" awk '
function keep(f, l) { l = tolower(f)
if (f == ENVIRON["OV"]) return 1
if (l ~ /\.env\.(example|sample|template|dist)$/) return 0
return l ~ /(\/|\.)env(\.[^\/]*)?$/ && l ~ /\.env/ || l ~ /\.(pem|key|p12|pfx|kdbx|ppk)$/ || l ~ /\.(db|db3|sqlite|sqlite3)(-wal|-shm|-journal)?$/ }
{ h = substr($0, 1, 64); f = substr($0, 67) }
s == 1 { now[f] = h; next }
s == 2 { last[f] = h; next }
{ fresh[f] = 1
if (!(f in now)) print f > (ENVIRON["N"] "/add")
else if (now[f] == h) same++
else if (keep(f)) print f > (ENVIRON["N"] "/kept")
else { print f > (ENVIRON["N"] "/change"); if (f in last && last[f] != now[f]) print f > (ENVIRON["N"] "/edited") } }
END { for (f in last) if (!(f in fresh) && !keep(f) && f != ENVIRON["SRC"] && now[f] == last[f]) print f > (ENVIRON["N"] "/del")
print "@same " same + 0 }' s=1 "$n/now" s=2 "$n/last" s=3 "$n/new"
}
`

func stageScript(project string, s model.ComposeSource) string {
	return uploadStart(project, s) + compareUpload + `(umask 077; mkdir -p "$u") && rm -rf -- "$u"/in-* && n=$(mktemp -d "$u/in-XXXXXX") || { echo '@exit 1'; exit 0; }
mkdir "$n/files" && tar -xpzf - -C "$n/files" && [ -e "$n/files/.kumo-complete" ] && rm -rf "$n/files/.kumo-complete" "$n/files/.git" && compare; code=$?
if [ "$code" = 0 ] && [ ! -f "$n/files/$src" ]; then for x in ` + strings.Join(composeNames, " ") + `; do [ -f "$n/files/${src%/*}/$x" ] && { echo '@compose'; code=3; }; done; fi
if [ "$code" = 0 ]; then echo "@id ${n##*/in-}"
for x in add change del kept edited; do echo "@$x $(wc -l < "$n/$x")"; sort "$n/$x" | head -n 60 | cut -c2-; done
else rm -rf -- "$n"; fi; echo "@exit $code"`
}

func parseUpload(out string) (model.Upload, error) {
	u := model.Upload{}
	lists := map[string]*model.UploadList{"@add": &u.Added, "@change": &u.Changed, "@del": &u.Removed, "@kept": &u.Kept, "@edited": &u.Edited}
	var into *model.UploadList
	for _, line := range strings.Split(out, "\n") {
		if name, ok := strings.CutPrefix(line, "/"); ok && into != nil {
			into.Files = append(into.Files, cleanReason(name))
			continue
		}
		mark, value, _ := strings.Cut(line, " ")
		if l := lists[mark]; l != nil {
			l.Total, _ = strconv.Atoi(strings.TrimSpace(value))
			l.Files, into = []string{}, l
		}
		switch mark {
		case "@same":
			u.Same, _ = strconv.Atoi(value)
		case "@id":
			u.ID = value
		}
	}
	if !ValidUpload(u.ID) {
		return u, ErrFileIncomplete
	}
	return u, nil
}

// withUpload connects and finds the files of a project imported to ~/kumo.
func withUpload(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, run func(*connection, model.ComposeSource) error) error {
	if !s.Terminal {
		return errors.New("terminal and files disabled")
	}
	if !ValidImportName(target.Project) {
		return ErrComposeSource
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	_, source, e := composeProject(ctx, c, target)
	if e == nil {
		_, e = composeCommand(target.Project, source) // validates the paths
	}
	if e != nil {
		return e
	}
	source.Files[0] = path.Clean(source.Files[0])
	return run(c, source)
}

// StageUpload leaves a new version of the files next to the project and tells
// what it would change. The project is not touched.
func (SSH) StageUpload(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, write func(*tar.Writer) error) (u model.Upload, e error) {
	e = withUpload(ctx, s, key, target, func(c *connection, source model.ComposeSource) error {
		out, e := c.send(ctx, stageScript(target.Project, source), write)
		switch {
		case strings.Contains(out, "@outside\n"):
			return ErrComposeSource
		case strings.Contains(out, "@compose\n"):
			return ErrUploadCompose
		case e != nil:
			return e
		}
		u, e = parseUpload(out)
		return e
	})
	return
}

// applyScript keeps what it is going to replace before it replaces anything.
// The id is noted first, so that even after a power cut the way back is known.
func applyScript(target model.ComposeTarget, s model.ComposeSource) string {
	return `{ ` + uploadStart(target.Project, s) + compareUpload + `id=` + target.Upload + `; n="$u/in-$id"
bad() { echo "$1"; echo '@exit 1'; exit 0; }
[ -d "$n/files" ] && [ ! -e "$u/up-$id" ] || bad 'the upload is no longer here'
compare >/dev/null || bad 'the files could not be compared'
while IFS= read -r f; do { [ -e "$d/$f" ] || [ -L "$d/$f" ]; } && bad "cannot be replaced: $f"; done < "$n/add"
sed 's,/[^/]*$,,' "$n/add" "$n/change" "$n/del" | sort -u > "$n/dirs"
while IFS= read -r f; do while [ "$f" != . ] && [ -n "$f" ]; do [ -L "$d/$f" ] && bad "a link is in the way: $f"; f=${f%/*}; done; done < "$n/dirs"
while IFS= read -r f; do [ -x "$d/$f" ] && printf '%s\0' "$f"; done < "$n/change" > "$n/run"; (cd "$n/files" && xargs -0 -r chmod +x < "$n/run")
cat "$n/change" "$n/del" > "$n/touched"
tar -cpf "$n/old.tar" -C "$d" -T "$n/touched" 2>&1 || bad 'the previous files could not be kept; nothing changed'
printf '%s\n' ` + quote(cleanReason(target.Name)) + ` > "$n/name"
sync 2>/dev/null; mv "$n" "$u/up-$id" && n="$u/up-$id" && printf '%s\n' "$id" >> "$u/stack" || bad 'nothing changed'
cat "$n/add" "$n/change" > "$n/put"
if tar -cpf - -C "$n/files" -T "$n/put" | (cd "$d" && tar -xpf - 2>&1) && (cd "$d" && tr '\n' '\0' < "$n/del" | xargs -0 -r rm -f --) &&
(cd "$n/files" && ` + fileList + `) | cmp -s - "$n/new" && (cd "$d" && cut -c67- "$n/new" | grep -vxF -f "$n/kept" | tr '\n' '\0' | xargs -0 -r sha256sum) > "$n/now" && grep -vF -f "$n/now" "$n/new" | cut -c67- | cmp -s - "$n/kept"; then
cp "$n/new" "$u/last"; cp "$n/name" "$u/last.name"; rm -rf -- "$n/files"
echo "new: $(wc -l < "$n/add"), changed: $(wc -l < "$n/change"), removed: $(wc -l < "$n/del")"; [ -s "$n/kept" ] && { echo 'kept from the server:'; cut -c3- "$n/kept"; }
head -n -3 "$u/stack" 2>/dev/null | while IFS= read -r o; do rm -rf -- "$u/up-$o"; done; tail -n 3 "$u/stack" > "$u/stack.new" && mv "$u/stack.new" "$u/stack"
echo '@exit 0'
else echo 'the files could not be written'; ` + undoUpload + `echo '@exit 1'; fi; } | ` + keepGoing
}

// undoUpload returns the files of $n, the last upload.
const undoUpload = `if (cd "$d" && tr '\n' '\0' < "$n/add" | xargs -0 -r rm -f --) && { [ ! -s "$n/touched" ] || (cd "$d" && tar -xpf "$n/old.tar" 2>&1); }; then
if [ -s "$n/last" ]; then cp "$n/last" "$u/last"; else rm -f "$u/last"; fi
sed '$d' "$u/stack" > "$u/stack.new" && mv "$u/stack.new" "$u/stack"; rm -rf -- "$n"
o=$(tail -n 1 "$u/stack"); if [ -n "$o" ] && [ -f "$u/up-$o/name" ]; then cp "$u/up-$o/name" "$u/last.name"; else rm -f "$u/last.name"; fi; back=0
else echo 'the previous files could not be put back'; back=1; fi
`

func backScript(target model.ComposeTarget, s model.ComposeSource) string {
	return `{ ` + uploadStart(target.Project, s) + `n="$u/up-` + target.Back + `"
[ "$(tail -n 1 "$u/stack" 2>/dev/null)" = ` + quote(target.Back) + ` ] && [ -f "$n/old.tar" ] || { echo 'that version is no longer here'; echo '@exit 1'; exit 0; }
` + undoUpload + `echo "@exit $back"; } | ` + keepGoing
}

// UploadMove puts an uploaded version in place, or takes the last one back.
func (SSH) UploadMove(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, out io.Writer) (move model.GitMove, e error) {
	if !s.Control || ValidUpload(target.Upload) == ValidUpload(target.Back) {
		return move, ErrUploadGone
	}
	e = withUpload(ctx, s, key, target, func(c *connection, source model.ComposeSource) error {
		head := func() (model.GitCommit, error) {
			text, e := c.command(uploadFolder(target.Project) + `if [ -f "$u/last" ]; then sha256sum < "$u/last" | cut -c1-40; else printf '%040d\n' 0; fi; cat "$u/last.name" 2>/dev/null; exit 0`)
			id, name, _ := strings.Cut(strings.TrimSpace(text), "\n")
			if e == nil && !model.ValidCommit(id) {
				e = ErrRemote
			}
			return model.GitCommit{ID: id, Subject: cleanReason(name)}, e
		}
		var e error
		if move.From, e = head(); e != nil {
			return e
		}
		script := backScript(target, source)
		if target.Upload != "" {
			script = applyScript(target, source)
		}
		if move.Code, e = c.follow(ctx, script, out); e != nil {
			return e
		}
		if move.To, e = head(); e != nil {
			return ErrInterrupted
		}
		return nil
	})
	return
}

// Uploads lists the versions that can be taken back, the last one first.
func (SSH) Uploads(ctx context.Context, s model.Server, key []byte, project string) ([]model.UploadedVersion, error) {
	list := []model.UploadedVersion{}
	if !s.Terminal || !ValidImportName(project) {
		return list, ErrComposeSource
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return list, e
	}
	defer c.Close()
	out, e := c.command(uploadFolder(project) + `tail -n 3 "$u/stack" 2>/dev/null | while IFS= read -r o; do [ -f "$u/up-$o/old.tar" ] && printf '%s\t%s\t%s\n' "$o" "$(date -u -r "$u/up-$o/old.tar" +%Y-%m-%dT%H:%M:%SZ)" "$(cat "$u/up-$o/name")"; done; exit 0`)
	if e != nil {
		return list, e
	}
	for _, line := range strings.Split(out, "\n") {
		p := strings.SplitN(line, "\t", 3)
		if len(p) == 3 && ValidUpload(p[0]) {
			list = append([]model.UploadedVersion{{ID: p[0], At: cleanReason(p[1]), Name: cleanReason(p[2])}}, list...)
		}
	}
	return list, nil
}
