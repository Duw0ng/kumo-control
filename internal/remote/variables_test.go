package remote

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestParseVariables(t *testing.T) {
	plan := model.ComposePlan{Warnings: []string{`The "FALTA" variable is not set. Defaulting to a blank string.`, `The "OTRA" variable is not set. Defaulting to a blank string.`}}
	parseVariables(&plan, "abc  -\n@vars\n"+`{"FALTA":{"Name":"FALTA"},"CON":{"DefaultValue":"x"},"OK":{"Required":true},"VACIA":{},"REQ":{"Required":true},"ACEPTA":{},"COMPOSE_PROFILES":{}}`+"\n@set\nOK set\nVACIA empty\nREQ empty\n@profiles\nextra\ndebug\n@active\n\"debug,nada\"\n@imported\n")
	got := map[string]string{}
	for _, v := range plan.Variables {
		got[v.Name] = v.State
	}
	want := map[string]string{"FALTA": "missing", "CON": "default", "OK": "set", "VACIA": "empty", "REQ": "missing", "ACEPTA": "default"}
	if len(got) != len(want) {
		t.Fatal(got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %s", k, got[k])
		}
	}
	if len(plan.Warnings) != 1 || !strings.Contains(plan.Warnings[0], "OTRA") {
		t.Error("only what the list says may be dropped", plan.Warnings)
	}
	if !slices.Equal(plan.Profiles, []string{"debug", "extra"}) || !slices.Equal(plan.ActiveProfiles, []string{"debug"}) {
		t.Error(plan.Profiles, plan.ActiveProfiles)
	}
	old := model.ComposePlan{Warnings: []string{`The "FALTA" variable is not set. Defaulting to a blank string.`}}
	parseVariables(&old, "@vars\n\n@set\n") // a Compose without that option
	if len(old.Warnings) != 1 || old.Variables == nil {
		t.Error(old)
	}
}

func TestSetEnv(t *testing.T) {
	got := setEnv("# nota\nA=1\nexport B = \"x\"\nA=2\nCOMPOSE=no", map[string]string{"A": "nuevo", "B": "", "Z": "it's $5"})
	want := "# nota\nA=1\nexport B = \"x\"\nA='nuevo'\nCOMPOSE=no\nZ=\"it's \\$5\"\n"
	if got != strings.Replace(want, "export B = \"x\"", "B=''", 1) {
		t.Error(got)
	}
	for _, bad := range []map[string]string{{"A B": "x"}, {"A": "x\ny"}, {"COMPOSE_PROFILES": "x"}, {"": "x"}} {
		if !errors.Is(ValidVariables(bad, nil), ErrVariables) {
			t.Error(bad)
		}
	}
	if ValidVariables(nil, nil) == nil || ValidVariables(nil, []string{"a,b"}) == nil || ValidVariables(nil, []string{}) != nil {
		t.Error("profiles")
	}
}

// What is written must be what Compose reads.
func TestEnvRoundTrip(t *testing.T) {
	if exec.Command("docker", "compose", "version").Run() != nil {
		t.Skip("docker compose not installed")
	}
	for _, v := range []string{"simple", "con espacio # no comentario", `$HOME ${X} $$`, `it's "raro" \ $5 ${A}`, `termina en \`, `C:\new\table`, `it's C:\new`, "", " espacios ", "ñandú=1"} {
		dir := t.TempDir()
		os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte("services:\n  a:\n    image: x\n    environment: {V: \"[${V}]\"}\n"), 0o600)
		os.WriteFile(filepath.Join(dir, ".env"), []byte(setEnv("", map[string]string{"V": v})), 0o600)
		c := exec.Command("docker", "compose", "--project-directory", dir, "config", "--format", "json", "--no-normalize")
		c.Dir = dir
		out, e := c.Output()
		wrote := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `$$`).Replace("[" + v + "]") // config escapes the dollar
		if e != nil || !strings.Contains(string(out), `"`+wrote+`"`) {
			t.Errorf("%q: %v %s", v, e, out)
		}
	}
}

func TestDatabaseAnswers(t *testing.T) {
	d, e := parseDatabase(model.EnginePostgres, `{"version":"16.4","uptime":60,"connections":3,"limit":100,"databases":[{"name":"a","size":10,"owner":"o","connections":2},{"name":"b","size":null,"owner":"p","connections":0}],"users":null}`)
	if e != nil || len(d.Databases) != 2 || *d.Databases[0].Size != 10 || d.Databases[1].Size != nil || d.Users == nil || d.Limit != 100 {
		t.Fatalf("%+v %v", d, e)
	}
	d, e = parseDatabase(model.EngineMySQL, "version\t10.11.6-MariaDB\nUptime\t5\nThreads_connected\t1\nmax_connections\t151\ndatabase\ttienda\t2048\nuser\troot\t%\tY\nuser\tana\tlocalhost\tN\n")
	if e != nil || *d.Databases[0].Size != 2048 || !d.Users[0].Admin || d.Users[1].Admin || d.Users[1].Host != "localhost" || d.Limit != 151 {
		t.Fatalf("%+v %v", d, e)
	}
	d, e = parseDatabase(model.EngineRedis, "# Server\r\nredis_version:7.0.15\r\nuptime_in_seconds:9\r\nconnected_clients:2\r\nused_memory:1000\r\naof_enabled:0\r\ndb0:keys=5,expires=0,avg_ttl=0\r\n@save\nsave\n\nmaxclients\n10000\n")
	if e != nil || d.Persistent || *d.Databases[0].Keys != 5 || d.Databases[0].Name != "0" || d.Limit != 10000 {
		t.Fatalf("%+v %v", d, e)
	}
	if _, e = parseDatabase(model.EngineRedis, ""); !errors.Is(e, ErrDatabase) {
		t.Fatal(e)
	}
}

func TestHeatAndTraffic(t *testing.T) {
	m := parseMetrics("@temp\nacpitz 27800\nx86_pkg_temp 61000\ncoretemp 63000\nnvme 70000\niwl -274000\n@net1\n100.00 9\n10 20\n5 5\nroute 999 999\n@net2\n100.50 9\n1034 20\n5 5\nroute 9999 9999\n")
	if m.Temperature == nil || *m.Temperature != 63 || m.Network == nil || m.Network.Received != 2048 || m.Network.Sent != 0 {
		t.Fatalf("%v %+v", m.Temperature, m.Network)
	}
	m = parseMetrics("@net1\n1.0 1\nroute 10 10\n@net2\n2.0 1\nroute 20 30\n")
	if m.Temperature != nil || m.Network == nil || m.Network.Sent != 20 {
		t.Fatalf("%+v", m.Network)
	}
	if m = parseMetrics("@net1\n1.0 1\n50 10\n@net2\n2.0 1\n5 30\n"); m.Network != nil {
		t.Fatal("a counter that went back")
	}
}
