package remote

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const oracleRules = `@ssh 22
@saved
@iptables
-P INPUT ACCEPT
-A INPUT -m state --state RELATED,ESTABLISHED -j ACCEPT
-A INPUT -p icmp -j ACCEPT
-A INPUT -i lo -j ACCEPT
-A INPUT -p tcp -m state --state NEW -m tcp --dport 22 -j ACCEPT
-A INPUT -p tcp -m tcp --dport 8443 -m comment --comment kumo -j ACCEPT
-A INPUT -j REJECT --reject-with icmp-host-prohibited
@ip6tables
-P INPUT ACCEPT
`

func TestTables(t *testing.T) {
	f, e := parseFirewall(oracleRules)
	if e != nil || f.Kind != "iptables" || f.Default != "deny" || !f.Saved || len(f.Rules) != 6 {
		t.Fatalf("%+v %v", f, e)
	}
	for i, fixed := range []bool{true, true, true, true, false, true} {
		if f.Rules[i].Fixed != fixed {
			t.Errorf("%d: %+v", i, f.Rules[i])
		}
	}
	if r := f.Rules[3]; r.Port != "22" || r.Action != "allow" || f.Rules[0].Action != "other" {
		t.Errorf("%+v", r)
	}
	script, e := openScript(f, model.FirewallRule{Port: "8080", Proto: "tcp"})
	if e != nil || script != "$S iptables -I INPUT 6 -p tcp --dport 8080 -m comment --comment kumo -j ACCEPT" {
		t.Error(script, e)
	}
	if script, e = closeScript(f, f.Rules[4].Text, false); e != nil || !strings.HasSuffix(script, "$S iptables -D INPUT 5") {
		t.Error(script, e)
	}
	if _, e = closeScript(f, f.Rules[3].Text, false); !errors.Is(e, ErrFirewallSSH) {
		t.Error("SSH", e)
	}
	if _, e = closeScript(f, "-A INPUT; reboot", false); !errors.Is(e, ErrFirewallGone) {
		t.Error(e)
	}
	if f, _ = parseFirewall("@ssh 22\n@iptables\n-P INPUT ACCEPT\n@ip6tables\n-P INPUT ACCEPT\n"); f.Kind != "none" {
		t.Error(f.Kind)
	}
}

func TestFixedRules(t *testing.T) {
	for _, x := range []struct {
		port, proto string
		ssh         int
		fixed       bool
	}{{"22", "tcp", 2200, true}, {"2200", "tcp", 2200, true}, {"2000:3000", "tcp", 2200, true}, {"2200", "", 2200, true}, {"2200", "udp", 2200, false}, {"80", "tcp", 2200, false}, {"80", "tcp", 0, true}, {"80,443", "tcp", 22, true}, {"", "tcp", 22, true}} {
		if fixedRule(model.FirewallRule{Port: x.port, Proto: x.proto, Action: "allow"}, x.ssh) != x.fixed {
			t.Error(x)
		}
	}
	for _, r := range []model.FirewallRule{{Port: "0", Proto: "tcp"}, {Port: "70000", Proto: "tcp"}, {Port: "90:80", Proto: "tcp"}, {Port: "80", Proto: "any"}, {Port: "80;x", Proto: "tcp"}, {Port: "80", Proto: "tcp", From: "any"}, {Port: "80", Proto: "tcp", From: "1.2.3.4;x"}, {Port: "80", Proto: "tcp", From: "fe80::1%x;reboot"}} {
		if ValidOpening(r) == nil {
			t.Error("accepted", r)
		}
	}
}

func local(script string) string {
	out, _ := exec.Command("sh", "-c", script).Output()
	return string(out)
}

// Runs the real programs. Only inside a network namespace of its own:
// KUMO_TEST_FIREWALL=1 unshare -n -m go test …
func TestRealFirewall(t *testing.T) {
	if os.Getenv("KUMO_TEST_FIREWALL") == "" {
		t.Skip("changes the firewall")
	}
	t.Setenv("SSH_CONNECTION", "1.1.1.1 5 2.2.2.2 22")
	read := func() model.Firewall {
		f, e := parseFirewall(local(firewallRead))
		if e != nil {
			t.Fatal(e)
		}
		return f
	}
	must := func(script string, e error) {
		t.Helper()
		if out := local(firewallScript(script)); e != nil || !strings.Contains(out, "@code 0") {
			t.Fatal(script, e, out)
		}
	}
	round := func(kind string) {
		before := read()
		if before.Kind != kind {
			t.Fatal(before.Kind)
		}
		for _, r := range []model.FirewallRule{{Port: "8081", Proto: "tcp"}, {Port: "6000:6010", Proto: "udp"}, {Port: "5432", Proto: "tcp", From: "10.0.0.0/8"}, {Port: "5433", Proto: "tcp", From: "2001:db8::/32"}} {
			if _, e := os.Stat("/proc/net/if_inet6"); e != nil && kind == "ufw" && strings.Contains(r.From, ":") {
				continue // ufw refuses it on a computer without IPv6
			}
			f := read()
			must(openScript(f, r))
			after := read()
			n := 0
			for _, x := range after.Rules {
				if x.Port == r.Port && x.Proto == r.Proto && x.From == r.From && x.Action == "allow" && x.Comment == "kumo" && !x.Fixed {
					n++
				}
			}
			if n == 0 {
				t.Fatalf("%s %+v: %+v", kind, r, after.Rules)
			}
		}
		for {
			f, found := read(), false
			for _, r := range f.Rules {
				if r.Comment == "kumo" {
					must(closeScript(f, r.Text, r.V6))
					found = true
					break
				}
			}
			if !found {
				break
			}
		}
		if after := read(); len(after.Rules) != len(before.Rules) {
			t.Fatalf("%s not as before: %+v", kind, after.Rules)
		}
	}
	local(`iptables -A INPUT -p tcp --dport 22 -j ACCEPT; iptables -A INPUT -j REJECT; ip6tables -A INPUT -p tcp --dport 22 -j ACCEPT; ip6tables -A INPUT -j DROP`)
	round("iptables")
	f := read()
	must(openScript(f, model.FirewallRule{Port: "99", Proto: "tcp"}))
	script, e := closeScript(read(), "-A INPUT -p tcp -m tcp --dport 99 -m comment --comment kumo -j ACCEPT", false)
	local("iptables -I INPUT 1 -i lo -j ACCEPT") // the list moved meanwhile
	if out := local(firewallScript(script)); e != nil || !strings.Contains(out, "@gone") {
		t.Fatal(e, out)
	}
	local(`iptables -F; ip6tables -F; ufw allow 22/tcp; ufw --force enable`)
	round("ufw")
}

func TestCanEnable(t *testing.T) {
	for out, want := range map[string]bool{
		"@ssh 22\n@ufwoff\n@iptables\n-P INPUT ACCEPT\n@ip6tables\n-P INPUT ACCEPT\n":                                                              true,
		"@ssh 22\n@ufwoff\n@iptables\n-P INPUT ACCEPT\n-A INPUT -j ufw-before-input\n@ip6tables\n-P INPUT ACCEPT\n-A INPUT -j ufw6-before-input\n": true,
		"@ssh 22\n@ufwoff\n@iptables\n-P INPUT ACCEPT\n-A INPUT -p tcp --dport 22 -j ACCEPT\n":                                                     false, // somebody already has rules
		"@ssh 22\n@ufwoff\n@iptables\n-P INPUT DROP\n":                                                                                             false,
		"@ssh 22\n@iptables\n-P INPUT ACCEPT\n":                                                                                                    false, // ufw is not installed
	} {
		if f, e := parseFirewall(out); e != nil || f.CanEnable != want {
			t.Errorf("%q: %+v", out, f)
		}
	}
	s := enableScript(2222, []model.FirewallRule{{Port: "80", Proto: "tcp"}})
	if ssh, on := strings.Index(s, "port 2222"), strings.Index(s, "--force enable"); ssh < 0 || ssh > on || strings.Index(s, "sleep 75") > on {
		t.Error("SSH and the way back must come before")
	}
}
