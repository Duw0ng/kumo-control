package remote

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// A test copy is another clone of the same repository in ~/kumo, with an
// override that separates everything the two projects would share.
var (
	ErrCopySource  = errors.New("only a project from Git with one ordinary Compose file can be copied")
	ErrCopyShared  = errors.New("the copy would share something with production")
	ErrCopyCompose = errors.New("Docker Compose on the server is too old or rejects the files")
	ErrCopyClone   = errors.New("the repository could not be downloaded")

	copyMark = regexp.MustCompile(`^# kumo:copy-of ([a-z0-9][a-z0-9_-]{0,62})\s*$`)
	partName = regexp.MustCompile(`^\.import-[A-Za-z0-9]{6}$`)
)

type copyConfig struct {
	Services map[string]copyService
	Volumes  map[string]copyShared
	Networks map[string]copyShared
}
type copyShared struct {
	Name     string
	External bool
}
type copyService struct {
	Build         any
	Image         string
	ContainerName string `json:"container_name"`
	NetworkMode   string `json:"network_mode"`
	Pid, Ipc      string
	Labels        map[string]string
	Networks      map[string]*struct {
		V4 string `json:"ipv4_address"`
		V6 string `json:"ipv6_address"`
	}
	Volumes []struct {
		Type, Source, Target string
		ReadOnly             bool `json:"read_only"`
	}
	Ports []struct {
		HostIP    string `json:"host_ip"`
		Target    int
		Published any
		Protocol  string
	}
}

func (p copyConfig) names() []string { return slices.Sorted(maps.Keys(p.Services)) }

// proxyLabels are read by web proxies: the copy would answer for the domain of
// the original.
func proxyLabel(k string) bool {
	return strings.HasPrefix(k, "traefik.") || k == "caddy" || strings.HasPrefix(k, "caddy.") || strings.HasPrefix(k, "caddy_")
}

func yamlText(s string) string {
	// A JSON text is also a YAML one. Compose already wrote each $ as $$.
	b, _ := json.Marshal(s)
	return string(b)
}

// separate writes the override. dir is the folder of the copy; busy, the ports
// taken on the server.
func separate(name, original, dir string, c copyConfig, busy map[int]bool) (string, []model.CopyPort, error) {
	if len(c.Services) == 0 {
		return "", nil, ErrCopyCompose
	}
	shared := func(service, what string) error { return fmt.Errorf("%w: %s %s", ErrCopyShared, service, what) }
	text := "# kumo:copy-of " + original + "\n# Written by Kumo: keeps this test copy apart from the original project.\nservices:\n"
	ports := []model.CopyPort{}
	for _, n := range c.names() {
		s := c.Services[n]
		if !serviceName.MatchString(n) {
			return "", nil, ErrCopyCompose
		}
		for _, mode := range []string{s.NetworkMode, s.Pid, s.Ipc} {
			if mode == "host" || strings.HasPrefix(mode, "container:") {
				return "", nil, shared(n, mode)
			}
		}
		for _, x := range s.Networks {
			if x != nil && (x.V4 != "" || x.V6 != "") {
				return "", nil, shared(n, x.V4+x.V6)
			}
		}
		for _, v := range s.Volumes {
			if v.Type == "bind" && !v.ReadOnly && v.Source != dir && !strings.HasPrefix(v.Source, dir+"/") {
				return "", nil, shared(n, v.Source)
			}
		}
		block := ""
		if s.ContainerName != "" {
			block += "    container_name: !reset null\n"
		}
		if s.Build != nil && s.Image != "" { // building would replace the image of the original
			block += "    image: " + yamlText(name+"-"+strings.ToLower(n)+":kumo-test") + "\n"
		}
		if len(s.Ports) > 0 {
			block += "    ports: !override\n"
			for _, p := range s.Ports {
				published, _ := strconv.Atoi(strings.Trim(fmt.Sprint(p.Published), "\""))
				if p.Published == nil || published < 1 {
					block += "      - " + yamlText(fmt.Sprintf("%d/%s", p.Target, p.Protocol)) + "\n"
					continue
				}
				next := published + 10000
				if published < 1024 {
					next = published + 18000
				}
				for ; next > 65535 || busy[next]; next++ {
					if next > 65535 {
						next = 20000
					}
				}
				busy[next] = true
				host := p.HostIP
				if strings.Contains(host, ":") {
					host = "[" + host + "]"
				}
				if host != "" {
					host += ":"
				}
				block += "      - " + yamlText(fmt.Sprintf("%s%d:%d/%s", host, next, p.Target, p.Protocol)) + "\n"
				ports = append(ports, model.CopyPort{Service: n, From: published, To: next})
			}
		}
		if slices.ContainsFunc(slices.Collect(maps.Keys(s.Labels)), proxyLabel) {
			kept := ""
			for _, k := range slices.Sorted(maps.Keys(s.Labels)) {
				if !proxyLabel(k) {
					kept += "      " + yamlText(k) + ": " + yamlText(s.Labels[k]) + "\n"
				}
			}
			if kept == "" {
				block += "    labels: !reset {}\n"
			} else {
				block += "    labels: !override\n" + kept
			}
		}
		if block != "" {
			text += "  " + yamlText(n) + ":\n" + block
		}
	}
	if strings.HasSuffix(text, "services:\n") {
		text = strings.TrimSuffix(text, "services:\n") + "services: {}\n"
	}
	own := func(title string, list map[string]copyShared) {
		block := ""
		for _, k := range slices.Sorted(maps.Keys(list)) {
			if x := list[k]; x.External || x.Name != name+"_"+k {
				block += "  " + yamlText(k) + ": !override {name: " + yamlText(name+"_"+k) + "}\n"
			}
		}
		if block != "" {
			text += title + ":\n" + block
		}
	}
	own("volumes", c.Volumes)
	own("networks", c.Networks)
	return text, ports, nil
}

// apart reads the final configuration again: what matters is not what Kumo
// wrote, but what Compose understood.
func apart(name string, c, original copyConfig) bool {
	if len(c.Services) == 0 || len(c.Services) != len(original.Services) {
		return false
	}
	taken := map[string]bool{}
	for _, s := range original.Services {
		for _, p := range s.Ports {
			if p.Published != nil {
				taken[fmt.Sprint(p.Published)] = true
			}
		}
	}
	for n, s := range c.Services {
		if s.ContainerName != "" || s.Build != nil && s.Image != "" && s.Image == original.Services[n].Image {
			return false
		}
		for k := range s.Labels {
			if proxyLabel(k) {
				return false
			}
		}
		for _, p := range s.Ports {
			if p.Published != nil && fmt.Sprint(p.Published) != "" && taken[fmt.Sprint(p.Published)] {
				return false
			}
		}
	}
	for _, list := range []map[string]copyShared{c.Volumes, c.Networks} {
		for _, x := range list {
			if x.External || !strings.HasPrefix(x.Name, name+"_") {
				return false
			}
		}
	}
	return true
}

// CopyProject downloads the repository of a project again, apart from it. It
// starts nothing.
func (SSH) CopyProject(ctx context.Context, s model.Server, key []byte, project, name, branch string) (out model.ProjectCopy, e error) {
	if !ValidImportName(name) || name == project {
		return out, ErrImportName
	}
	if branch != "" && !branchName.MatchString(branch) {
		return out, ErrImportURL
	}
	e = withSource(ctx, s, key, project, func(c *connection, source model.ComposeSource) error {
		if withOverride(source) {
			source.Files = source.Files[:1]
		}
		if !plainSource(source) || len(source.EnvFiles) > 1 || len(source.EnvFiles) == 1 && source.EnvFiles[0] != path.Join(source.Dir, ".env") {
			return ErrCopySource
		}
		if nameTaken(ctx, c, name) {
			return ErrImportExists
		}
		file := path.Base(source.Files[0])
		text, e := c.command(copyScript(project, name, branch, file, source.Dir))
		if e != nil {
			return e
		}
		p := sections(text)
		part := strings.TrimSpace(p["part"])
		if !partName.MatchString(part) {
			for mark, failure := range map[string]error{"@exists": ErrImportExists, "@source": ErrCopySource, "@override": ErrCopySource, "@clone": ErrCopyClone} {
				if strings.Contains(text, mark+"\n") {
					return failure
				}
			}
			return ErrRemote
		}
		done := false
		defer func() {
			if !done {
				c.command(`rm -rf -- "$HOME/kumo/` + part + `"`)
			}
		}()
		dir := strings.TrimSpace(p["dir"])
		var original, first, last copyConfig
		if json.Unmarshal([]byte(p["original"]), &original) != nil || json.Unmarshal([]byte(p["config"]), &first) != nil {
			return ErrCopyCompose
		}
		busy := map[int]bool{}
		for _, w := range strings.Fields(p["busy"]) {
			n, _ := strconv.Atoi(w)
			busy[n] = true
		}
		// Stopped containers of the original do not show in the list above.
		for _, x := range original.Services {
			for _, q := range x.Ports {
				n, _ := strconv.Atoi(fmt.Sprint(q.Published))
				busy[n] = true
			}
		}
		override, ports, e := separate(name, project, dir, first, busy)
		if e != nil {
			return e
		}
		text, e = c.command(`cd "$HOME/kumo/` + part + `/files" && printf %s ` + base64.StdEncoding.EncodeToString([]byte(override)) + ` | base64 -d > compose.override.yaml && chmod 600 compose.override.yaml && docker compose -p ` + quote(name) + ` -f ` + quote(file) + ` -f compose.override.yaml config --format json 2>/dev/null </dev/null; exit 0`)
		if e != nil {
			return e
		}
		if json.Unmarshal([]byte(text), &last) != nil || !apart(name, last, original) {
			return ErrCopyCompose
		}
		text, e = c.command(`final="$HOME/kumo/"` + quote(name) + `; [ -e "$final" ] || { mv "$HOME/kumo/` + part + `/files" "$final" && rmdir "$HOME/kumo/` + part + `" && echo done; }; exit 0`)
		if e != nil {
			return ErrInterrupted
		}
		if strings.TrimSpace(text) != "done" {
			return ErrImportExists
		}
		done = true
		out = model.ProjectCopy{Name: name, File: file, Ports: ports}
		return nil
	})
	return
}

func copyScript(project, name, branch, file, dir string) string {
	option := `b=$(git -C ` + quote(dir) + ` symbolic-ref --short -q HEAD); `
	if branch != "" {
		option = "b=" + quote(branch) + "; "
	}
	return `LC_ALL=C; export LC_ALL; [ -n "$HOME" ] || exit 1
( ` + gitFolder(dir) + ` ) || { echo '@source'; exit 0; }
final="$HOME/kumo/"` + quote(name) + `; [ -e "$final" ] && { echo '@exists'; exit 0; }
u=$(git -C ` + quote(dir) + ` config --get remote.origin.url); ` + option + `[ -n "$u" ] && [ -n "$b" ] || { echo '@source'; exit 0; }
` + gitAccess(project) + `mkdir -p "$HOME/kumo" && part=$(mktemp -d "$HOME/kumo/.import-XXXXXX") || exit 1
timeout 100 git clone -q --depth 1 --branch "$b" -- "$u" "$part/files" </dev/null >/dev/null 2>&1 || { rm -rf -- "$part"; echo '@clone'; exit 0; }
cd "$part/files" || exit 1
for f in ` + strings.Join(overrideNames, " ") + `; do [ -e "$f" ] && { cd /; rm -rf -- "$part"; echo '@override'; exit 0; }; done
[ -f ` + quote(file) + ` ] || { cd /; rm -rf -- "$part"; echo '@source'; exit 0; }
[ -f ` + quote(path.Join(dir, ".env")) + ` ] && [ ! -e .env ] && cp -- ` + quote(path.Join(dir, ".env")) + ` .env && chmod 600 .env
n="$HOME/.kumo/keys/"` + quote(name) + `; [ -f "$k" ] && [ ! -e "$n" ] && { (umask 077; cp -- "$k" "$n"); }
echo '@part'; basename "$part"; echo '@dir'; pwd
echo '@busy'; { ss -H -tuln 2>/dev/null | awk '{print $5}' | sed 's/.*://'; docker ps -a --format '{{.Ports}}' 2>/dev/null | grep -oE ':[0-9]+->' | tr -dc '0-9\n'; } | sort -un
echo '@original'; ( cd ` + quote(dir) + ` && docker compose -p ` + quote(project) + ` -f ` + quote(file) + ` config --format json 2>/dev/null </dev/null | tr -d '\n' ); echo
echo '@config'; docker compose -p ` + quote(name) + ` -f ` + quote(file) + ` config --format json 2>/dev/null </dev/null | tr -d '\n'; echo
exit 0`
}

// copiesScript lists the test copies of a project, or whose copy it is.
func copiesScript(project, dir string) string {
	return `echo '@copies'; for f in ` + quote(dir) + `/compose.override.yaml "$HOME"/kumo/*/compose.override.yaml; do [ -f "$f" ] || continue; m=$(head -n 1 -- "$f"); case "$m" in '# kumo:copy-of '*) d=$(dirname -- "$f"); printf '%s\t%s\t%s\n' "$(basename -- "$d")" "$m" "$(git -C "$d" log -1 ` + commitFormat + ` 2>/dev/null)";; esac; done; echo '@end'
`
}

func parseCopies(project, out string, g *model.GitStatus) {
	_, rest, ok := strings.Cut(out, "@copies\n")
	rest, _, _ = strings.Cut(rest, "@end")
	g.Copies = []model.GitCopy{}
	if !ok {
		return
	}
	for _, line := range strings.Split(rest, "\n") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 || !ValidImportName(f[0]) {
			continue
		}
		m := copyMark.FindStringSubmatch(f[1])
		if m == nil {
			continue
		}
		if f[0] == project {
			g.CopyOf = m[1]
		} else if commit, ok := parseCommit(f[2]); ok && m[1] == project {
			g.Copies = append(g.Copies, model.GitCopy{Name: f[0], Head: commit})
		}
	}
}

// fromCopy brings the exact commit that runs in a test copy, without asking the
// repository again. The copy must still be one of this project, on that commit.
// The branch does not have it yet, so what it had is noted: only something
// newer than that is news.
func fromCopy(target model.ComposeTarget) string {
	return `c="$HOME/kumo/"` + quote(target.From) + `
[ "$(head -n 1 -- "$c/compose.override.yaml" 2>/dev/null)" = ` + quote("# kumo:copy-of "+target.Project) + ` ] && [ "$(git -C "$c" rev-parse HEAD)" = ` + target.Commit + ` ] && GIT_ALLOW_PROTOCOL=file git fetch --no-tags --update-shallow "$c" HEAD </dev/null 2>&1 || { echo 'the test copy changed'; echo '@exit 1'; exit 0; }
b=$(git symbolic-ref --short -q HEAD); base=$(timeout 20 git ls-remote origin "refs/heads/$b" </dev/null 2>/dev/null | cut -f1)
git config kumo.promoted ` + target.Commit + ` && git config kumo.base "${base:-none}"
`
}
