package remote

import (
	"context"
	"errors"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrFirewallRule = errors.New("invalid firewall rule")
	ErrFirewallKind = errors.New("Kumo cannot change this firewall")
	ErrFirewallSSH  = errors.New("that rule may be the way into the server")
	ErrFirewallGone = errors.New("the rule changed or is no longer there")
	ErrFirewallFail = errors.New("the firewall refused the change")

	portText = regexp.MustCompile(`^[0-9]{1,5}(:[0-9]{1,5})?$`)
	ufwLine  = regexp.MustCompile(`^(.+?)\s{2,}(ALLOW|DENY|REJECT|LIMIT)(?: (IN|OUT|FWD))?\s+(.*)$`)
)

const firewallRead = `LC_ALL=C; export LC_ALL; PATH=$PATH:/usr/sbin:/sbin
if [ "$(id -u)" = 0 ]; then S=; elif sudo -n true >/dev/null 2>&1; then S='sudo -n'; else echo '@sudo'; exit 0; fi
printf '@ssh %s\n' "$(printf '%s' "$SSH_CONNECTION" | cut -d' ' -f4)"
if command -v ufw >/dev/null 2>&1 && $S ufw status 2>/dev/null | grep -q '^Status: active'; then echo '@ufw'; $S ufw status verbose 2>/dev/null
elif command -v firewall-cmd >/dev/null 2>&1 && $S firewall-cmd --state >/dev/null 2>&1; then echo '@firewalld'
elif command -v iptables >/dev/null 2>&1; then
command -v ufw >/dev/null 2>&1 && echo '@ufwoff'
{ command -v netfilter-persistent >/dev/null 2>&1 && [ -d /etc/iptables ]; } && echo '@saved'
echo '@iptables'; $S iptables -S INPUT 2>/dev/null; echo '@ip6tables'; $S ip6tables -S INPUT 2>/dev/null
else echo '@none'; fi; exit 0`

func parseFirewall(out string) (model.Firewall, error) {
	f := model.Firewall{Kind: "unknown", Rules: []model.FirewallRule{}}
	section := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimRight(line, "\r ")
		if port, ok := strings.CutPrefix(line, "@ssh "); ok {
			f.SSH, _ = strconv.Atoi(port)
			continue
		}
		switch line {
		case "@sudo":
			return f, ErrServiceSudo
		case "@ufwoff":
			f.CanEnable = true
			continue
		case "@saved":
			f.Saved = true
			continue
		case "@ufw", "@iptables", "@firewalld", "@none":
			section, f.Kind = line, line[1:]
			f.Saved = f.Saved || line == "@ufw"
			continue
		case "@ip6tables":
			section = line
			continue
		}
		switch section {
		case "@ufw":
			if d, ok := strings.CutPrefix(line, "Default: "); ok {
				f.Default, _, _ = strings.Cut(d, " ")
			} else if r, ok := ufwRule(line); ok {
				f.Rules = append(f.Rules, r)
			}
		case "@iptables", "@ip6tables":
			if p, ok := strings.CutPrefix(line, "-P INPUT "); ok {
				if section == "@iptables" {
					f.Default = map[string]string{"ACCEPT": "allow"}[p]
					if f.Default == "" {
						f.Default = "deny"
					}
				}
			} else if f.CanEnable && strings.HasPrefix(line, "-A INPUT -j ufw") {
				continue // what ufw leaves, empty, when it is turned off
			} else if strings.HasPrefix(line, "-A INPUT ") {
				r := tableRule(line)
				r.V6 = section == "@ip6tables"
				f.Rules = append(f.Rules, r)
			}
		}
	}
	// A last rule that stops everything is how these tables usually deny.
	if f.Kind == "iptables" && f.Default == "allow" {
		for _, r := range f.Rules {
			if !r.V6 && r.Action != "allow" && r.Port == "" && r.From == "" && r.Proto == "" {
				f.Default = "deny"
			}
		}
		if f.Default == "allow" && len(f.Rules) == 0 {
			f.Kind = "none"
		}
	}
	f.CanEnable = f.CanEnable && f.Kind == "none"
	for i, r := range f.Rules {
		f.Rules[i].Fixed = fixedRule(r, f.SSH)
	}
	return f, nil
}

// fixedRule: only openings of ports that are not the one of SSH can go. The
// rest, like answers to connections or the final refusal, hold the others up.
func fixedRule(r model.FirewallRule, ssh int) bool {
	if r.Action != "allow" || r.Port == "" || ssh == 0 {
		return true
	}
	from, to, _ := strings.Cut(r.Port, ":")
	a, e := strconv.Atoi(from)
	b := a
	if e == nil && to != "" {
		b, e = strconv.Atoi(to)
	}
	return e != nil || r.Proto != "udp" && a <= ssh && ssh <= b || r.Proto != "udp" && a <= 22 && 22 <= b
}

func ufwRule(line string) (model.FirewallRule, bool) {
	line, comment, _ := strings.Cut(line, "#")
	m := ufwLine.FindStringSubmatch(strings.TrimSpace(line))
	if m == nil || m[3] == "OUT" || m[3] == "FWD" {
		return model.FirewallRule{}, false
	}
	to, from := strings.TrimSpace(m[1]), strings.TrimSpace(m[4])
	r := model.FirewallRule{Text: cleanReason(strings.Join(strings.Fields(line), " ")), Comment: cleanReason(comment), V6: strings.Contains(to, "(v6)") || strings.Contains(from, "(v6)")}
	r.Action = map[string]string{"ALLOW": "allow", "LIMIT": "allow"}[m[2]]
	if r.Action == "" {
		r.Action = "deny"
	}
	to = strings.TrimSpace(strings.ReplaceAll(to, "(v6)", ""))
	from = strings.TrimSpace(strings.ReplaceAll(from, "(v6)", ""))
	port, proto, _ := strings.Cut(to, "/")
	if portText.MatchString(port) && !strings.Contains(proto, "(") {
		r.Port, r.Proto = port, proto
	} else {
		r.Action = "other" // an application profile or one address
	}
	if from != "Anywhere" {
		if from != "" && !strings.Contains(from, " ") {
			r.From = from
		} else {
			r.Action = "other"
		}
	}
	return r, true
}

func tableRule(line string) model.FirewallRule {
	r := model.FirewallRule{Text: cleanReason(line), Action: "other"}
	words := strings.Fields(line)[2:]
	plain := true
	for i := 0; i < len(words); i++ {
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		switch words[i] {
		case "-p":
			r.Proto = next
		case "-s":
			r.From = strings.TrimSuffix(next, map[bool]string{true: "/128", false: "/32"}[strings.Contains(next, ":")])
		case "--dport", "--dports":
			r.Port = next
		case "--comment":
			r.Comment = strings.Trim(next, `"`)
		case "-j":
			switch next {
			case "ACCEPT":
				r.Action = "allow"
			case "DROP", "REJECT":
				r.Action = "deny"
			}
		case "-m":
			if next != "tcp" && next != "udp" && next != "comment" && next != "state" && next != "conntrack" {
				plain = false
			}
		case "--state", "--ctstate":
			// "NEW" is the usual way to write an opening; the rest are answers.
			plain = plain && next == "NEW"
		case "--reject-with":
		default:
			plain = false
		}
		i++
	}
	if !plain {
		r.Action = "other"
	}
	return r
}

// Firewall reads the rules for what comes in. It changes nothing.
func (SSH) Firewall(ctx context.Context, s model.Server, key []byte) (model.Firewall, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.Firewall{}, e
	}
	defer c.Close()
	return c.firewall(ctx)
}

func (c *connection) firewall(ctx context.Context) (model.Firewall, error) {
	out, e := c.command(firewallRead)
	if e != nil {
		if timedOut(ctx, e) {
			e = ErrTimeout
		}
		return model.Firewall{}, e
	}
	return parseFirewall(out)
}

// ValidOpening accepts one port or range, tcp or udp, from anywhere or from one
// address or network.
func ValidOpening(r model.FirewallRule) error {
	from, to, ranged := strings.Cut(r.Port, ":")
	a, e := strconv.Atoi(from)
	b := a
	if ranged && e == nil {
		b, e = strconv.Atoi(to)
	}
	if !portText.MatchString(r.Port) || e != nil || a < 1 || b > 65535 || b < a || r.Proto != "tcp" && r.Proto != "udp" {
		return ErrFirewallRule
	}
	if r.From != "" {
		if _, e := netip.ParsePrefix(r.From); e != nil {
			if ip, e := netip.ParseAddr(r.From); e != nil || ip.Zone() != "" {
				return ErrFirewallRule
			}
		}
	}
	return nil
}

func openScript(f model.Firewall, r model.FirewallRule) (string, error) {
	v6 := strings.Contains(r.From, ":")
	switch f.Kind {
	case "ufw":
		from := r.From
		if from == "" {
			from = "any"
		}
		return "$S ufw allow proto " + r.Proto + " from " + from + " to any port " + r.Port + " comment kumo", nil
	case "iptables":
		source := ""
		if r.From != "" {
			source = " -s " + r.From
		}
		script := ""
		for _, table := range []struct {
			tool string
			v6   bool
		}{{"iptables", false}, {"ip6tables", true}} {
			if r.From != "" && v6 != table.v6 {
				continue
			}
			// Just before the first rule that refuses, or it would never be read.
			place, found, any := 0, 0, false
			for _, x := range f.Rules {
				if x.V6 != table.v6 {
					continue
				}
				any = true
				if place++; found == 0 && x.Action == "deny" {
					found = place
				}
			}
			if table.v6 && !any && r.From == "" {
				continue // IPv6 has no rules here
			}
			how := "-A INPUT"
			if found > 0 {
				how = "-I INPUT " + strconv.Itoa(found)
			}
			if script != "" {
				script += " && "
			}
			script += "$S " + table.tool + " " + how + " -p " + r.Proto + source + " --dport " + r.Port + " -m comment --comment kumo -j ACCEPT"
		}
		return script, nil
	}
	return "", ErrFirewallKind
}

func closeScript(f model.Firewall, text string, v6 bool) (string, error) {
	place := 0
	for _, r := range f.Rules {
		if r.V6 == v6 {
			place++
		}
		if r.Text != text || r.V6 != v6 {
			continue
		}
		if r.Fixed {
			return "", ErrFirewallSSH
		}
		switch f.Kind {
		case "ufw":
			if ValidOpening(model.FirewallRule{Port: r.Port, Proto: "tcp", From: r.From}) != nil || r.Proto != "" && r.Proto != "tcp" && r.Proto != "udp" {
				return "", ErrFirewallKind
			}
			from, action := r.From, "allow"
			if from == "" {
				from = "any"
			}
			if strings.Contains(r.Text, " LIMIT ") {
				action = "limit"
			}
			proto := ""
			if r.Proto != "" {
				proto = "proto " + r.Proto + " "
			}
			return "$S ufw --force delete " + action + " " + proto + "from " + from + " to any port " + r.Port, nil
		case "iptables":
			tool := "iptables"
			if v6 {
				tool = "ip6tables"
			}
			n := strconv.Itoa(place)
			// Another program may have changed the list since it was read.
			return `[ "$($S ` + tool + ` -S INPUT ` + n + `)" = ` + quote(text) + ` ] || { echo '@gone'; exit 0; }; $S ` + tool + ` -D INPUT ` + n, nil
		}
		return "", ErrFirewallKind
	}
	return "", ErrFirewallGone
}

// ChangeFirewall opens a port or removes an opening, and returns the rules as
// they are left. It never touches the port of SSH nor turns a firewall on.
func (SSH) ChangeFirewall(ctx context.Context, s model.Server, key []byte, open *model.FirewallRule, text string, v6 bool) (model.Firewall, error) {
	var none model.Firewall
	if !s.Control || !s.Terminal {
		return none, errors.New("change not allowed")
	}
	if open != nil {
		if e := ValidOpening(*open); e != nil {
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
	var script string
	if open != nil {
		for _, r := range now.Rules {
			if r.Action == "allow" && r.Port == open.Port && r.From == open.From && (r.Proto == open.Proto || r.Proto == "") && r.V6 == strings.Contains(open.From, ":") {
				return now, nil // already open
			}
		}
		script, e = openScript(now, *open)
	} else {
		script, e = closeScript(now, text, v6)
	}
	if e != nil {
		return none, e
	}
	save := ""
	if now.Kind == "iptables" && now.Saved {
		save = " && $S netfilter-persistent save"
	}
	out, e := c.command(firewallScript(script + save))
	if e != nil {
		return none, e
	}
	if strings.Contains(out, "@gone") {
		return none, ErrFirewallGone
	}
	if !strings.Contains(out, "@code 0") {
		return none, ErrFirewallFail
	}
	after, e := c.firewall(ctx)
	if e != nil {
		return after, e
	}
	// ufw answers that all is well even when it found nothing to remove.
	if open == nil && countRule(after, text, v6) >= countRule(now, text, v6) || open != nil && len(after.Rules) <= len(now.Rules) {
		return after, ErrFirewallFail
	}
	return after, nil
}

func countRule(f model.Firewall, text string, v6 bool) (n int) {
	for _, r := range f.Rules {
		if r.Text == text && r.V6 == v6 {
			n++
		}
	}
	return
}

func firewallScript(change string) string {
	return `LC_ALL=C; export LC_ALL; PATH=$PATH:/usr/sbin:/sbin; [ "$(id -u)" = 0 ] && S= || S='sudo -n'
{ ` + strings.Replace(change, "echo '@gone'", "echo '@gone' >&3", 1) + `; } 3>&1 >/dev/null 2>&1; echo "@code $?"`
}
