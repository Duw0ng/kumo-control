package remote

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const systemSample = `@services
ssh.service loaded active running OpenBSD Secure Shell server
cron.service loaded inactive dead Regular background program
* certbot.service loaded failed failed Certbot renewal
auditd.service not-found inactive dead auditd.service
@ports
udp   UNCONN 0      0      127.0.0.53%lo:53         0.0.0.0:*
tcp   LISTEN 0      4096   127.0.0.1:5432      0.0.0.0:*    users:(("postgres",pid=9,fd=5))
tcp   LISTEN 0      4096   0.0.0.0:22      0.0.0.0:*
tcp   LISTEN 0      4096   [::]:22      [::]:*
tcp   LISTEN 0      4096   *:80      *:*
tcp   LISTEN 0      4096   [::1]:631      [::]:*
tcp   LISTEN 0      4096   10.0.0.5:9000      0.0.0.0:*
tcp   LISTEN 0      4096   127.0.0.1:9000      0.0.0.0:*
@processes
  812 ubuntu    2.5 2048000  3600 java
    2 root      0.0     0  9999 kthreadd
  900 root      0.1  1024    60 tmux: server
@apt
checked 1767139200
reboot
Listing...
curl/noble-updates 8.5.0-2 amd64 [upgradable from: 8.5.0-1]
openssl/noble-updates,noble-security 3.0.13-1 arm64 [upgradable from: 3.0.12-9]
`

func TestParseSystem(t *testing.T) {
	s := parseSystem(systemSample)
	if len(s.Services) != 3 || s.Services[0].Name != "certbot" || s.Services[1].Name != "ssh" || s.Services[1].Description != "OpenBSD Secure Shell server" {
		t.Errorf("%+v", s.Services)
	}
	want := map[int]string{22: model.ScopeAll, 53: model.ScopeLocal, 80: model.ScopeAll, 631: model.ScopeLocal, 5432: model.ScopeLocal, 9000: model.ScopeSpecific}
	if len(s.Ports) != len(want) {
		t.Errorf("%+v", s.Ports)
	}
	for _, p := range s.Ports {
		if want[p.Port] != p.Scope || p.Port == 5432 && p.Process != "postgres" {
			t.Errorf("%+v", p)
		}
	}
	if len(s.Processes) != 2 || s.Processes[0].Memory != 2048000*1024 || s.Processes[1].Name != "tmux: server" {
		t.Errorf("%+v", s.Processes)
	}
	u := s.Updates
	if u == nil || u.Total != 2 || u.Security != 1 || !u.RebootRequired || u.CheckedAt == nil || u.Packages[0].Name != "openssl" || u.Packages[0].From != "3.0.12-9" {
		t.Errorf("%+v", u)
	}
}

func TestSystemUnknownIsNotEmpty(t *testing.T) {
	s := parseSystem("@ports\n")
	if s.Services != nil || s.Processes != nil || s.Updates != nil || s.Ports == nil {
		t.Fatalf("%+v", s)
	}
	if u := parseSystem("@apt\na/b 1 amd64 [upgradable from: 0]\nincomplete\n").Updates; u != nil {
		t.Fatal("half a list shown as whole")
	}
}

// The command must be valid for a plain sh and end well with tools missing.
func TestSystemCommandRuns(t *testing.T) {
	for _, path := range []string{"", "/nowhere"} {
		c := exec.Command("/bin/sh", "-c", systemCommand)
		if path != "" {
			c.Env = []string{"PATH=" + path}
		}
		out, e := c.Output()
		if e != nil {
			t.Fatal(e)
		}
		s := parseSystem(string(out))
		if path == "" && strings.Contains(string(out), "@processes") && len(s.Processes) == 0 {
			t.Error("no process read")
		}
		if path != "" && (s.Services != nil || s.Updates != nil) {
			t.Errorf("%+v", s)
		}
	}
}
