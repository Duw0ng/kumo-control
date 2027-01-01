package remote

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrFirewallOn     = errors.New("Kumo cannot turn this firewall on")
	ErrFirewallUndone = errors.New("Kumo could not enter again, so the firewall was left off")
)

const firewallMark = `"$HOME/.kumo/firewall-on"`

// enableScript opens the way for SSH first, and leaves an order to turn the
// firewall off again unless Kumo proves that it can still come in.
func enableScript(ssh int, ports []model.FirewallRule) string {
	s := `LC_ALL=C; export LC_ALL; PATH=$PATH:/usr/sbin:/sbin; [ "$(id -u)" = 0 ] && S= || S='sudo -n'
m=` + firewallMark + `; mkdir -p "$HOME/.kumo" && : >"$m" || exit 0
open_() { $S ufw prepend allow "$@" comment kumo >/dev/null 2>&1 || $S ufw allow "$@" comment kumo >/dev/null 2>&1; }
open_ proto tcp from any to any port ` + strconv.Itoa(ssh) + ` || exit 0
$S ufw default deny incoming >/dev/null 2>&1 && $S ufw default allow outgoing >/dev/null 2>&1 || exit 0
`
	for _, r := range ports {
		from := r.From
		if from == "" {
			from = "any"
		}
		s += `$S ufw allow proto ` + r.Proto + ` from ` + from + ` to any port ` + r.Port + ` comment kumo >/dev/null 2>&1 || exit 0
`
	}
	return s + `n=$(command -v setsid || command -v nohup); $n sh -c 'sleep 75; [ -f "$1" ] || exit 0; rm -f "$1"; if [ "$(id -u)" = 0 ]; then ufw disable; else sudo -n ufw disable; fi' kumo "$m" </dev/null >/dev/null 2>&1 &
$S ufw --force enable >/dev/null 2>&1 && echo '@on' || { rm -f "$m"; $S ufw disable >/dev/null 2>&1; }; exit 0`
}

// EnableFirewall turns ufw on with SSH and the chosen ports open.
func (SSH) EnableFirewall(ctx context.Context, s model.Server, key []byte, ports []model.FirewallRule) (model.Firewall, error) {
	var none model.Firewall
	if !s.Control || !s.Terminal {
		return none, errors.New("change not allowed")
	}
	if len(ports) > 50 {
		return none, ErrFirewallRule
	}
	for _, r := range ports {
		if e := ValidOpening(r); e != nil {
			return none, e
		}
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return none, e
	}
	defer c.Close()
	now, e := c.firewall(ctx)
	if e != nil {
		return none, e
	}
	if !now.CanEnable || now.SSH < 1 {
		return none, ErrFirewallOn
	}
	out, e := c.command(enableScript(now.SSH, ports))
	// Without an answer the connection may have been cut: the new one decides.
	if e == nil && !strings.Contains(out, "@on") {
		return none, ErrFirewallFail
	}
	for range 4 {
		try, stop := context.WithTimeout(ctx, 12*time.Second)
		fresh, e := connect(try, s, key)
		if e != nil {
			stop()
			if pause(ctx, 2*time.Second) != nil {
				break
			}
			continue
		}
		// Gone means that the order to go back already ran.
		out, e := fresh.command(`m=` + firewallMark + `; [ -f "$m" ] && rm -f "$m" && echo kept; exit 0`)
		if e == nil && strings.TrimSpace(out) == "kept" {
			after, e := fresh.firewall(try)
			fresh.Close()
			stop()
			if e == nil && after.Kind != "ufw" {
				e = ErrFirewallFail
			}
			return after, e
		}
		fresh.Close()
		stop()
		break
	}
	return none, ErrFirewallUndone
}
