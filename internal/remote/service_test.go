package remote

import (
	"errors"
	"testing"
)

func TestServiceGuard(t *testing.T) {
	for _, x := range []struct {
		name, action string
		want         error
	}{
		{"nginx", "stop", nil}, {"postgresql@16-main", "restart", nil}, {"docker", "restart", nil},
		{"docker", "stop", ErrServiceCore}, {"containerd", "disable", ErrServiceCore}, {"ssh", "restart", ErrServiceCore}, {"sshd", "stop", ErrServiceCore},
		{"systemd-networkd", "restart", ErrServiceCore}, {"user@1000", "stop", ErrServiceCore}, {"NetworkManager", "stop", ErrServiceCore}, {"ufw", "stop", ErrServiceCore},
		{"nginx", "mask", ErrServiceAction}, {"-x", "stop", ErrServiceAction}, {"a b", "stop", ErrServiceAction}, {"a'b", "stop", ErrServiceAction}, {"a;b", "stop", ErrServiceAction}, {"", "stop", ErrServiceAction}, {"a\nb", "stop", ErrServiceAction},
	} {
		if e := ServiceGuard(x.name, x.action); !errors.Is(e, x.want) || x.want == nil && e != nil {
			t.Errorf("%s %s: %v", x.action, x.name, e)
		}
	}
}

func TestParseService(t *testing.T) {
	d, e := parseService("nginx", "@code 1\nDescription=A web=server\nActiveState=failed\nSubState=failed\nResult=exit-code\nUnitFileState=enabled\n@log\n2026 uno\n\n2026 \x1b[31mdos\n")
	if e != nil || d.Done || d.Slow || d.State != "failed" || d.Result != "exit-code" || d.Boot != "enabled" || d.Description != "A web=server" || len(d.Log) != 2 || d.Log[1] != "2026 [31mdos" || d.Core {
		t.Fatalf("%+v %v", d, e)
	}
	if d, _ = parseService("docker", "@code 124\nResult=success\n@log\n"); !d.Slow || d.Done || d.Result != "" || !d.Core || d.Fixed || len(d.Log) != 0 {
		t.Fatalf("%+v", d)
	}
	for out, want := range map[string]error{"@tool\n": ErrServiceTool, "@missing\n": ErrServiceMissing, "@sudo\n": ErrServiceSudo} {
		if _, e := parseService("x", out); !errors.Is(e, want) {
			t.Error(out, e)
		}
	}
}
