package remote

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrServiceCore    = errors.New("this service keeps the server reachable")
	ErrServiceMissing = errors.New("service not found")
	ErrServiceTool    = errors.New("the server does not use systemd")
	ErrServiceSudo    = errors.New("the SSH user cannot manage services without a password")
	ErrServiceAction  = errors.New("invalid service action")

	unitName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9@:_.-]{0,199}$`)
	// Without these the server, or the way into it, could be lost.
	coreService = regexp.MustCompile(`^(ssh|sshd|dropbear|dbus|dbus-broker|networking|network|NetworkManager|networkd-dispatcher|wpa_supplicant|dhcpcd|ufw|firewalld|nftables|iptables|netfilter-persistent|tailscaled|cloudflared|zerotier-one|polkit|polkitd)$|^(systemd-|getty@|serial-getty@|user@|user-runtime-dir@|wg-quick@|openvpn|cloud-)`)
	engine      = []string{"docker", "containerd", "podman"}
)

// ServiceGuard tells whether Kumo may do it. The container engine can be
// restarted, but not left stopped: Kumo works through it.
func ServiceGuard(name, action string) error {
	if !unitName.MatchString(name) || !slices.Contains([]string{"start", "stop", "restart", "enable", "disable"}, action) {
		return ErrServiceAction
	}
	if coreService.MatchString(name) || slices.Contains(engine, name) && (action == "stop" || action == "disable") {
		return ErrServiceCore
	}
	return nil
}

const serviceHead = `LC_ALL=C; export LC_ALL; { command -v systemctl >/dev/null 2>&1 && [ -d /run/systemd/system ]; } || { echo '@tool'; exit 0; }
if [ "$(id -u)" = 0 ]; then S=; elif sudo -n -l systemctl >/dev/null 2>&1; then S='sudo -n'; else S=no; fi
systemctl show "$U" -p LoadState 2>/dev/null | grep -Eq '=(loaded|masked)$' || { echo '@missing'; exit 0; }
`
const serviceState = `systemctl show "$U" -p Description -p ActiveState -p SubState -p Result -p UnitFileState 2>/dev/null
`

// Service reads the state of one service and the end of its log.
func (SSH) Service(ctx context.Context, s model.Server, key []byte, name string) (model.ServiceDetail, error) {
	if !unitName.MatchString(name) {
		return model.ServiceDetail{}, ErrServiceAction
	}
	return service(ctx, s, key, name, `[ "$S" != no ] || S=
`+serviceState+`echo '@log'
$S journalctl -u "$U" -n 200 --no-pager -q -o short-iso 2>/dev/null | tail -c 100000`)
}

// ChangeService runs one action and tells how the service was left. A slow one
// goes on in the server after the answer.
func (SSH) ChangeService(ctx context.Context, s model.Server, key []byte, name, action string) (model.ServiceDetail, error) {
	if !s.Control {
		return model.ServiceDetail{}, errors.New("change not allowed")
	}
	if e := ServiceGuard(name, action); e != nil {
		return model.ServiceDetail{}, e
	}
	return service(ctx, s, key, name, `[ "$S" != no ] || { echo '@sudo'; exit 0; }
timeout 20 $S systemctl `+action+` "$U" >/dev/null 2>&1; echo "@code $?"
`+serviceState+`echo '@log'
$S journalctl -u "$U" -n 30 --no-pager -q -o short-iso 2>/dev/null | tail -c 30000`)
}

func service(ctx context.Context, s model.Server, key []byte, name, script string) (model.ServiceDetail, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.ServiceDetail{}, e
	}
	defer c.Close()
	out, e := c.command("U='" + name + ".service'\n" + serviceHead + script)
	if e != nil {
		if timedOut(ctx, e) {
			return model.ServiceDetail{}, ErrTimeout
		}
		return model.ServiceDetail{}, e
	}
	return parseService(name, out)
}

func parseService(name, out string) (model.ServiceDetail, error) {
	d := model.ServiceDetail{Name: name, Log: []string{}, Done: true, Core: ServiceGuard(name, "stop") != nil}
	d.Fixed = ServiceGuard(name, "restart") != nil
	state, log, _ := strings.Cut(out, "@log\n")
	for _, line := range strings.Split(state, "\n") {
		line = strings.TrimSpace(line)
		switch line {
		case "@tool":
			return d, ErrServiceTool
		case "@missing":
			return d, ErrServiceMissing
		case "@sudo":
			return d, ErrServiceSudo
		}
		if code, ok := strings.CutPrefix(line, "@code "); ok {
			d.Done, d.Slow = code == "0", code == "124"
			continue
		}
		k, v, _ := strings.Cut(line, "=")
		v = cleanReason(v)
		switch k {
		case "Description":
			d.Description = v
		case "ActiveState":
			d.State = v
		case "SubState":
			d.Detail = v
		case "Result":
			if v != "success" {
				d.Result = v
			}
		case "UnitFileState":
			d.Boot = v
		}
	}
	for _, line := range strings.Split(strings.TrimSpace(log), "\n") {
		if line != "" {
			d.Log = append(d.Log, clip(line))
		}
	}
	return d, nil
}

func clip(line string) string {
	r := []rune(strings.Map(func(r rune) rune {
		if r < ' ' && r != '\t' || r == 0x7f {
			return -1
		}
		return r
	}, line))
	return string(r[:min(len(r), 2000)])
}
