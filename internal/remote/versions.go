package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrVersionMissing = errors.New("that version is no longer on the server")
	ErrVersionFiles   = errors.New("the project uses other files now")

	versionID = regexp.MustCompile(`^\d{8}T\d{6}Z-[a-f0-9]{16}$`)
)

func ValidVersion(id string) bool { return versionID.MatchString(id) }

// versionFolder is outside the project: Compose, Git and backups of the
// project never see it. The copies stay on the server, readable only by the
// SSH user, because environment files hold passwords.
func versionFolder(project string) string {
	return `v="$HOME/.kumo/versions/"` + quote(project)
}

// sourceFiles adds the .env that Compose reads by itself. It may not exist, so
// every script treats that last one as optional.
func sourceFiles(s model.ComposeSource) []string {
	files := slices.Concat(s.Files, s.EnvFiles)
	if len(s.EnvFiles) == 0 {
		files = append(files, path.Join(s.Dir, ".env"))
	}
	return files
}

func optional(i int, s model.ComposeSource) bool { return i >= len(s.Files)+len(s.EnvFiles) }

// keepScript copies the files as they are now unless the newest copy is equal.
// It runs in a subshell and its failure never changes the result of Compose.
func keepScript(project string, s model.ComposeSource) string {
	copies, all := "", ""
	for i, f := range sourceFiles(s) {
		all += " " + quote(f)
		one := `cat -- ` + quote(f) + ` > "$p/` + strconv.Itoa(i) + `"`
		if optional(i, s) {
			one = `{ [ ! -e ` + quote(f) + ` ] || ` + one + `; }`
		}
		copies += ` && ` + one + ` && printf '%s\n' ` + quote(f) + ` >> "$p/paths"`
	}
	return `(umask 077; ` + versionFolder(project) + `; mkdir -p "$v" || exit
h=$(cat --` + all + ` 2>/dev/null | sha256sum | cut -c1-16); case "$(ls -1 "$v" | tail -n 1)" in *-"$h") exit;; esac
p=$(mktemp -d "$v/.part-XXXXXX")` + copies + ` && mv "$p" "$v/$(date -u +%Y%m%dT%H%M%SZ)-$h"
ls -1 "$v" | grep -E '^[0-9]{8}T[0-9]{6}Z-[a-f0-9]{16}$' | head -n -20 | while read -r old; do rm -rf -- "$v/$old"; done) >/dev/null 2>&1`
}

func listScript(project string, s model.ComposeSource) string {
	script := `LC_ALL=C; export LC_ALL; ` + versionFolder(project) + `; cd "$v" 2>/dev/null || exit 0
for d in $(ls -1r); do [ -f "$d/paths" ] || continue; echo "@v $d"`
	for i, f := range sourceFiles(s) {
		script += `; [ ! -e "$d/` + strconv.Itoa(i) + `" ] && [ ! -e ` + quote(f) + ` ] || cmp -s -- "$d/` + strconv.Itoa(i) + `" ` + quote(f) + ` || echo "@d ` + strconv.Itoa(i) + `"`
	}
	return script + `; done; exit 0`
}

func parseVersions(s model.ComposeSource, out string) []model.ComposeVersion {
	list := []model.ComposeVersion{}
	files := sourceFiles(s)
	for _, line := range strings.Split(out, "\n") {
		if id, ok := strings.CutPrefix(line, "@v "); ok && ValidVersion(id) {
			at := id[:4] + "-" + id[4:6] + "-" + id[6:8] + "T" + id[9:11] + ":" + id[11:13] + ":" + id[13:15] + "Z"
			list = append(list, model.ComposeVersion{ID: id, At: at, Current: true, Changed: []string{}})
		} else if n, ok := strings.CutPrefix(line, "@d "); ok && len(list) > 0 {
			if i, e := strconv.Atoi(n); e == nil && i >= 0 && i < len(files) {
				last := &list[len(list)-1]
				last.Current, last.Changed = false, append(last.Changed, files[i])
			}
		}
	}
	return list
}

// withSource connects and finds the files of a project.
func withSource(ctx context.Context, s model.Server, key []byte, project string, run func(*connection, model.ComposeSource) error) error {
	if !s.Terminal {
		return errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	defer c.Close()
	_, source, e := composeProject(ctx, c, model.ComposeTarget{Project: project})
	if e == nil {
		_, e = composeCommand(project, source) // validates the paths
	}
	if e != nil {
		return e
	}
	return run(c, source)
}

func (SSH) ComposeVersions(ctx context.Context, s model.Server, key []byte, project string) (list []model.ComposeVersion, e error) {
	e = withSource(ctx, s, key, project, func(c *connection, source model.ComposeSource) error {
		out, e := c.command(listScript(project, source))
		list = parseVersions(source, out)
		return e
	})
	return
}

// ComposeVersion shows the files of one version next to the current ones.
// Files that may hold passwords are only named.
func (SSH) ComposeVersion(ctx context.Context, s model.Server, key []byte, project, id string) (files []model.VersionFile, e error) {
	files = []model.VersionFile{}
	if !ValidVersion(id) {
		return files, ErrVersionMissing
	}
	e = withSource(ctx, s, key, project, func(c *connection, source model.ComposeSource) error {
		script := versionFolder(project) + `/` + id + `; [ -f "$v/paths" ] || { echo '@missing'; exit 0; }`
		for i, f := range source.Files {
			if !Sensitive(f) {
				script += `; echo "@f ` + strconv.Itoa(i) + ` $(head -c 40000 "$v/` + strconv.Itoa(i) + `" | base64 | tr -d '\n') $(head -c 40000 ` + quote(f) + ` | base64 | tr -d '\n')"`
			}
		}
		out, e := c.command(script + "; exit 0")
		if e != nil {
			return e
		}
		if strings.HasPrefix(out, "@missing") {
			return ErrVersionMissing
		}
		texts := map[string][]string{}
		for _, line := range strings.Split(out, "\n") {
			if p := strings.Split(line, " "); len(p) == 4 && p[0] == "@f" {
				texts[p[1]] = p[2:]
			}
		}
		for i, f := range sourceFiles(source) {
			item := model.VersionFile{Path: f, Hidden: true}
			if t, ok := texts[strconv.Itoa(i)]; ok {
				then, _ := base64.StdEncoding.DecodeString(t[0])
				now, _ := base64.StdEncoding.DecodeString(t[1])
				item.Hidden, item.Then, item.Now = false, strings.ToValidUTF8(string(then), "�"), strings.ToValidUTF8(string(now), "�")
			}
			files = append(files, item)
		}
		return nil
	})
	return
}

func restoreScript(project, id string, s model.ComposeSource) string {
	files := sourceFiles(s)
	paths, writable, write := "", "", ""
	for i, f := range files {
		n := strconv.Itoa(i)
		paths += quote(f) + " "
		if optional(i, s) {
			// Without a copy the present one stays: Kumo does not delete it.
			writable += ` && { [ ! -e "$v/$i/` + n + `" ] || [ ! -e ` + quote(f) + ` ] || [ -w ` + quote(f) + ` ]; }`
			write += ` && { [ ! -e "$v/$i/` + n + `" ] || cat "$v/$i/` + n + `" > ` + quote(f) + `; }`
			continue
		}
		writable += ` && [ -w ` + quote(f) + ` ] && [ -r "$v/$i/` + n + `" ]`
		// In place: a single file mounted in a container must keep its identity.
		write += ` && cat "$v/$i/` + n + `" > ` + quote(f)
	}
	return `LC_ALL=C; export LC_ALL; trap '' HUP PIPE; ` + versionFolder(project) + `; i=` + id + `
[ -f "$v/$i/paths" ] || { echo '@missing'; exit 0; }
[ "$(printf '%s\n' ` + paths + `)" = "$(cat "$v/$i/paths")" ] || { echo '@files'; exit 0; }
[ -d "$v"` + ` ]` + writable + ` || { echo '@denied'; exit 0; }
` + keepScript(project, s) + `
true` + write + ` && echo '@restored'; exit 0`
}

// RestoreVersion puts old files back, after keeping a copy of the present
// ones. Containers do not change until the project is applied.
func (SSH) RestoreVersion(ctx context.Context, s model.Server, key []byte, project, id string) error {
	if !ValidVersion(id) {
		return ErrVersionMissing
	}
	return withSource(ctx, s, key, project, func(c *connection, source model.ComposeSource) error {
		out, e := c.command(restoreScript(project, id, source))
		switch {
		case e != nil:
			return e
		case strings.Contains(out, "@restored"):
			return nil
		case strings.Contains(out, "@missing"):
			return ErrVersionMissing
		case strings.Contains(out, "@files"):
			return ErrVersionFiles
		case strings.Contains(out, "@denied"):
			return ErrFilePermission
		}
		return ErrFileIncomplete
	})
}
