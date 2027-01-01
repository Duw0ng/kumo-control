package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrJoinFiles   = errors.New("the project does not have one ordinary Compose file")
	ErrJoinTaken   = errors.New("the project already has an override file")
	ErrJoinNames   = errors.New("both networks have a service with the same name")
	ErrJoinNetwork = errors.New("the proxy has no network that a project can join")

	joinMark    = regexp.MustCompile(`^# kumo:network ([A-Za-z0-9][A-Za-z0-9_.-]{0,200}) ([A-Za-z0-9._,-]+)\r?\n`)
	networkName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,200}$`)
	serviceName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,200}$`)
)

// overrideNames are the files Compose adds by itself to an ordinary one.
var overrideNames = []string{"compose.override.yaml", "compose.override.yml", "docker-compose.override.yaml", "docker-compose.override.yml"}

func plainSource(s model.ComposeSource) bool {
	return len(s.Files) == 1 && slices.Contains(composeNames, path.Base(s.Files[0])) && path.Dir(s.Files[0]) == path.Clean(s.Dir)
}

// sameSource accepts containers created before and after an override appeared:
// Compose only recreates the ones that change.
func sameSource(a, b model.ComposeSource) (model.ComposeSource, bool) {
	if reflect.DeepEqual(a, b) {
		return a, true
	}
	if len(a.Files) > len(b.Files) {
		a, b = b, a
	}
	short := b
	if withOverride(b) {
		short.Files = b.Files[:1]
	}
	return b, plainSource(a) && reflect.DeepEqual(a, short)
}

func withOverride(s model.ComposeSource) bool {
	return len(s.Files) == 2 && slices.Contains(overrideNames, path.Base(s.Files[1])) && path.Dir(s.Files[1]) == path.Clean(s.Dir)
}

// joined adds Kumo's own override to a project that was created before it. An
// override written by somebody else is not Kumo's to add.
func joined(c *connection, s model.ComposeSource) (model.ComposeSource, error) {
	if withOverride(s) { // deleted to undo it
		out, e := c.command(`[ -e ` + quote(s.Files[1]) + ` ] || echo gone; exit 0`)
		if e == nil && strings.TrimSpace(out) == "gone" {
			s.Files = s.Files[:1]
		}
		return s, e
	}
	if !plainSource(s) {
		return s, nil
	}
	script := ""
	for _, n := range overrideNames {
		f := quote(path.Join(s.Dir, n))
		script += `[ -f ` + f + ` ] && head -n 1 -- ` + f + ` | grep -qE '^# kumo:(network|copy-of) ' && echo ` + quote(n) + `; `
	}
	out, e := c.command(script + "exit 0")
	if e != nil {
		return s, e
	}
	if n := strings.TrimSpace(out); slices.Contains(overrideNames, n) {
		s.Files = append(slices.Clone(s.Files), path.Join(s.Dir, n))
	}
	return s, nil
}

func overrideText(network string, services []string, defaults bool) string {
	slices.Sort(services)
	services = slices.Compact(services)
	text := "# kumo:network " + network + " " + strings.Join(services, ",") + `
# Written by Kumo: lets the web proxy reach this project through Docker, without
# opening ports. Delete this file and apply the project to undo it.
services:
`
	for _, s := range services {
		text += "  " + s + ":\n    networks:\n"
		if defaults {
			text += "      default: {}\n"
		}
		text += "      kumo-proxy: {}\n"
	}
	return text + "networks:\n  kumo-proxy:\n    external: true\n    name: " + network + "\n"
}

func (c proxyContainer) service() string { return c.Labels[labelService] }

// network is the one where the proxy can find other containers by their name,
// or empty.
func (p *proxy) network() string {
	if p.onHost() {
		return ""
	}
	options := []string{}
	for n := range p.unit.NetworkSettings.Networks {
		if n != "bridge" && networkName.MatchString(n) { // the default one has no names
			options = append(options, n)
		}
	}
	slices.Sort(options)
	if home := p.unit.Labels[labelProject] + "_default"; slices.Contains(options, home) {
		return home
	}
	if len(options) == 0 {
		return ""
	}
	return options[0]
}

// joinPlan decides the network and refuses if a name would become ambiguous:
// Docker answers a service name with any container that has it in a shared
// network, so visits or passwords could reach the wrong project.
func (p *proxy) joinPlan(name string) (target proxyContainer, network string, defaults bool, e error) {
	if !p.Ready || p.onHost() {
		return target, "", false, ErrJoinNetwork
	}
	i := slices.IndexFunc(p.all, func(c proxyContainer) bool { return c.name() == name })
	if i < 0 {
		return target, "", false, ErrSiteTarget
	}
	target = p.all[i]
	project := target.Labels[labelProject]
	if !projectName.MatchString(project) || !serviceName.MatchString(target.service()) || project == p.unit.Labels[labelProject] {
		return target, "", false, ErrJoinFiles
	}
	if mode := target.HostConfig.NetworkMode; mode == "host" || mode == "none" || strings.HasPrefix(mode, "container:") {
		return target, "", false, ErrJoinNetwork
	}
	if network = p.network(); network == "" {
		return target, "", false, ErrJoinNetwork
	}
	mine, others, projects := map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}
	for _, c := range p.all {
		of := c.Labels[labelProject]
		if projects[of] == nil {
			projects[of] = map[string]bool{}
		}
		projects[of][c.service()] = true
	}
	for _, c := range p.all {
		if c.Labels[labelProject] == project {
			mine[c.service()], mine[c.name()] = true, true
			continue
		}
		if _, there := c.NetworkSettings.Networks[network]; !there {
			continue
		}
		// Two projects of one service each never look for one another, and the
		// proxy finds them by the name of the container.
		single := strings.Contains(c.Labels[labelConfigFiles], ".override.") && len(projects[c.Labels[labelProject]]) == 1 && len(projects[project]) == 1
		if !single {
			others[c.service()] = true
		}
		others[c.name()] = true
	}
	for n := range mine {
		if n != "" && others[n] {
			return target, "", false, ErrJoinNames
		}
	}
	_, defaults = target.NetworkSettings.Networks[project+"_default"]
	return target, network, defaults, nil
}

// JoinProxy writes, next to the project's Compose file, an override that puts
// the service in the proxy's network. Nothing changes until it is applied.
func (SSH) JoinProxy(ctx context.Context, s model.Server, key []byte, container string) (project string, e error) {
	if !s.Control {
		return "", errors.New("container control disabled")
	}
	e = withProxy(ctx, s, key, func(c *connection, p *proxy) error {
		target, network, defaults, e := p.joinPlan(container)
		if e != nil {
			return e
		}
		project = target.Labels[labelProject]
		source := composeSource(target.Labels)
		if withOverride(source) { // Kumo's own, or refused below
			source.Files = source.Files[:1]
		}
		if !plainSource(source) {
			return ErrJoinFiles
		}
		if _, e = composeCommand(project, source); e != nil {
			return e
		}
		base := path.Base(source.Files[0])
		file := path.Join(source.Dir, strings.TrimSuffix(base, path.Ext(base))+".override"+path.Ext(base))
		check := ""
		for _, n := range overrideNames {
			if other := path.Join(source.Dir, n); other != file {
				check += `[ -e ` + quote(other) + ` ] && { echo '@taken'; exit 0; }; `
			}
		}
		out, e := c.command(check + `f=` + quote(file) + `; [ -e "$f" ] || { echo '@new'; exit 0; }; head -n 1 -- "$f"; exit 0`)
		if e != nil {
			return e
		}
		services := []string{target.service()}
		if !strings.HasPrefix(out, "@new") {
			m := joinMark.FindStringSubmatch(out)
			if m == nil {
				return ErrJoinTaken
			}
			if m[1] == network {
				services = append(services, strings.Split(m[2], ",")...)
			}
		}
		text := base64.StdEncoding.EncodeToString([]byte(overrideText(network, services, defaults)))
		out, e = c.command(`f=` + quote(file) + `; printf %s ` + quote(text) + ` | base64 -d > "$f" 2>/dev/null && echo '@ok'; exit 0`)
		if e == nil && !strings.Contains(out, "@ok") {
			e = ErrFilePermission
		}
		return e
	})
	return project, e
}
