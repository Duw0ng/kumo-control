package remote

import (
	"context"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

// systemCommand only reads. Each part starts with a mark and is skipped when
// the server lacks the tool. "apt list" reads the lists already downloaded: it
// neither connects nor needs root. Processes come without their arguments.
const systemCommand = `LC_ALL=C; export LC_ALL
has() { command -v "$1" >/dev/null 2>&1; }
if has systemctl && [ -d /run/systemd/system ]; then echo '@services'; systemctl list-units --type=service --all --no-legend --plain --no-pager --full 2>/dev/null | head -n 500; fi
if has ss; then echo '@ports'; ss -H -tulnp 2>/dev/null | head -n 500; fi
if p=$(ps -eo pid=,user=,pcpu=,rss=,etimes=,comm= --sort=-rss 2>/dev/null); then echo '@processes'; printf '%s\n' "$p" | head -n 25; fi
if has apt && [ -d /var/lib/apt/lists ]; then echo '@apt'; stat -c 'checked %Y' /var/lib/apt/periodic/update-success-stamp 2>/dev/null || stat -c 'checked %Y' /var/lib/apt/lists 2>/dev/null
if [ -e /run/reboot-required ] || [ -e /var/run/reboot-required ]; then echo reboot; fi
if has timeout; then timeout 12 apt list --upgradable 2>/dev/null || echo incomplete; else apt list --upgradable 2>/dev/null; fi; fi
exit 0`

const listedPackages = 100

var (
	upgradable = regexp.MustCompile(`^([^/\s]+)/(\S+) (\S+) \S+ \[upgradable from: ([^\]]+)\]$`)
	processOf  = regexp.MustCompile(`users:\(\("([^"]+)"`)
)

// System reads what runs outside Docker.
func (SSH) System(ctx context.Context, s model.Server, key []byte) (model.System, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.System{}, e
	}
	defer c.Close()
	out, e := c.command(systemCommand)
	if e != nil {
		if timedOut(ctx, e) {
			return model.System{}, ErrTimeout
		}
		return model.System{}, e
	}
	return parseSystem(out), nil
}

func parseSystem(out string) model.System {
	sections, name := map[string][]string{}, ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r")
		if mark, ok := strings.CutPrefix(line, "@"); ok && slices.Contains([]string{"services", "ports", "processes", "apt"}, mark) {
			name = mark
			sections[name] = []string{}
		} else if name != "" && strings.TrimSpace(line) != "" {
			sections[name] = append(sections[name], line)
		}
	}
	var s model.System
	if lines, ok := sections["services"]; ok {
		s.Services = parseServices(lines)
	}
	if lines, ok := sections["ports"]; ok {
		s.Ports = parsePorts(lines)
	}
	if lines, ok := sections["processes"]; ok {
		s.Processes = parseProcesses(lines)
	}
	if lines, ok := sections["apt"]; ok {
		s.Updates = parseUpdates(lines)
	}
	return s
}

func parseServices(lines []string) []model.SystemService {
	list := []model.SystemService{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) > 0 && !strings.HasSuffix(f[0], ".service") {
			f = f[1:] // some versions draw a dot before units with problems
		}
		if len(f) < 4 || f[1] == "not-found" {
			continue
		}
		list = append(list, model.SystemService{Name: cleanReason(strings.TrimSuffix(f[0], ".service")), State: cleanReason(f[2]), Detail: cleanReason(f[3]), Description: cleanReason(strings.Join(f[4:], " "))})
	}
	rank := func(s model.SystemService) int {
		switch s.State {
		case "failed":
			return 0
		case "active":
			return 2
		case "inactive":
			return 3
		}
		return 1 // starting, stopping
	}
	sort.SliceStable(list, func(i, j int) bool {
		if a, b := rank(list[i]), rank(list[j]); a != b {
			return a < b
		}
		return list[i].Name < list[j].Name
	})
	return list
}

func parsePorts(lines []string) []model.ListeningPort {
	type id struct {
		protocol string
		port     int
	}
	found := map[id]*model.ListeningPort{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 6 || f[0] != "tcp" && f[0] != "udp" {
			continue
		}
		cut := strings.LastIndex(f[4], ":")
		if cut < 0 {
			continue
		}
		port, e := strconv.Atoi(f[4][cut+1:])
		if e != nil {
			continue
		}
		address, _, _ := strings.Cut(strings.Trim(f[4][:cut], "[]"), "%")
		address = strings.Trim(address, "[]")
		scope := model.ScopeSpecific
		if ip, e := netip.ParseAddr(address); address == "*" || e == nil && ip.Unmap().IsUnspecified() {
			scope = model.ScopeAll
		} else if e == nil && ip.Unmap().IsLoopback() {
			scope = model.ScopeLocal
		}
		k := id{f[0], port}
		p := found[k]
		if p == nil {
			p = &model.ListeningPort{Protocol: f[0], Port: port, Scope: scope}
			found[k] = p
		}
		// The widest one is what matters.
		if scope == model.ScopeAll || scope == model.ScopeSpecific && p.Scope == model.ScopeLocal {
			p.Scope = scope
		}
		if address = cleanReason(address); !slices.Contains(p.Addresses, address) {
			p.Addresses = append(p.Addresses, address)
		}
		if m := processOf.FindStringSubmatch(line); m != nil {
			p.Process = cleanReason(m[1])
		}
	}
	list := []model.ListeningPort{}
	for _, p := range found {
		sort.Strings(p.Addresses)
		list = append(list, *p)
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Port != list[j].Port {
			return list[i].Port < list[j].Port
		}
		return list[i].Protocol < list[j].Protocol
	})
	return list
}

func parseProcesses(lines []string) []model.Process {
	list := []model.Process{}
	for _, line := range lines {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		pid, e1 := strconv.Atoi(f[0])
		cpu, e2 := strconv.ParseFloat(f[2], 64)
		rss, e3 := strconv.ParseInt(f[3], 10, 64)
		seconds, e4 := strconv.ParseInt(f[4], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || e4 != nil || rss == 0 { // kernel threads use no memory of their own
			continue
		}
		list = append(list, model.Process{PID: pid, User: cleanReason(f[1]), CPU: cpu, Memory: rss * 1024, Seconds: seconds, Name: cleanReason(strings.Join(f[5:], " "))})
	}
	return list
}

func parseUpdates(lines []string) *model.Updates {
	u := &model.Updates{Packages: []model.Package{}}
	for _, line := range lines {
		if line == "incomplete" {
			return nil // half a list would say fewer updates than there are
		}
		if line == "reboot" {
			u.RebootRequired = true
			continue
		}
		if at, ok := strings.CutPrefix(line, "checked "); ok {
			if n, e := strconv.ParseInt(at, 10, 64); e == nil {
				when := time.Unix(n, 0).UTC()
				u.CheckedAt = &when
			}
			continue
		}
		m := upgradable.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		p := model.Package{Name: cleanReason(m[1]), From: cleanReason(m[4]), To: cleanReason(m[3]), Security: strings.Contains(m[2], "-security")}
		u.Total++
		if p.Security {
			u.Security++
		}
		u.Packages = append(u.Packages, p)
	}
	sort.SliceStable(u.Packages, func(i, j int) bool { return u.Packages[i].Security && !u.Packages[j].Security })
	u.Packages = u.Packages[:min(len(u.Packages), listedPackages)]
	return u
}
