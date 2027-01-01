package remote

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The script runs with a docker that is not one: it answers what each case
// says and writes down what it was asked.
func TestHomeRecovery(t *testing.T) {
	const fake = `#!/bin/sh
echo "$*" >>"$HOME/asked"
case "$*" in
*pg_database*) [ "$DATABASES" = error ] && exit 1; echo "$DATABASES";;
*"DELETE FROM settings"*) exit "${CONFIRM:-0}";;
*RENAME*) exit "${RENAME:-0}";;
"compose ps"*) echo id;;
"inspect"*) v=$(sed -n "s/^KUMO_VERSION='\(.*\)'/\1/p" "$HOME/kumo/kumo-control/.env"); [ "$v" = "$BROKEN" ] && echo "kumo-control:$v|unhealthy|0" || echo "kumo-control:${RUNNING:-$v}|healthy|0";;
info*) exit "${DOWN:-0}";;
esac`
	for _, x := range []struct {
		name, phase, databases string
		env                    []string
		ok                     bool
		version, marker        string
		swapped                bool
	}{
		{"the question fails", "back", "error", nil, false, "", "", false},
		{"no copy to go back to", "back", "kumo", nil, false, "", "", false},
		{"only the copy", "back", "kumo_before", nil, false, "", "", false},
		{"the names do not change", "back", "kumo kumo_before", []string{"RENAME=1"}, false, "", "", false},
		{"goes back", "back", "kumo kumo_before", nil, true, "1", "old", true},
		{"had already changed", "back", "kumo kumo_failed", nil, true, "1", "old", false},
		{"cut before starting", "swap", "kumo kumo_before", nil, true, "1", "old", true},
		{"the new one works", "try", "kumo kumo_before", nil, true, "2", "new", false},
		{"the new one does not", "try", "kumo kumo_before", []string{"BROKEN=2"}, true, "1", "old", true},
		{"the new one does not and the question fails", "try", "error", []string{"BROKEN=2"}, false, "", "", false},
		{"confirmed", "kept", "kumo kumo_before", nil, true, "2", "old", false},
		{"the confirmation is not written", "try", "kumo kumo_before", []string{"CONFIRM=1"}, false, "", "", false},
		{"without Docker", "try", "kumo kumo_before", []string{"DOWN=1"}, false, "", "", false},
		{"of alpha.28", "", "kumo kumo_before", nil, true, "2", "new", false},
		{"unknown", "other", "kumo kumo_before", nil, false, "", "", false},
	} {
		t.Run(x.name, func(t *testing.T) {
			home := t.TempDir()
			d := filepath.Join(home, "kumo", "kumo-control")
			os.MkdirAll(d, 0o700)
			for name, text := range map[string]string{
				"kumo/kumo-control/.env": "KUMO_VERSION='2'\n", "kumo/kumo-control/.env.before": "KUMO_VERSION='1'\n",
				"kumo/kumo-control/compose.yaml": "new", "kumo/kumo-control/compose.before": "old",
				"kumo/kumo-control/compose.override.yaml": "# kumo:network new", "kumo/kumo-control/.extra.before": "# kumo:network old",
				"kumo/kumo-control/.kumo-home": "old", "kumo/kumo-control/.home.before": "old", "kumo/kumo-control/.home.next": "new",
			} {
				os.WriteFile(filepath.Join(home, name), []byte(text), 0o600)
			}
			if x.phase != "" {
				os.WriteFile(filepath.Join(d, ".kumo-phase"), []byte(x.phase+"\n"), 0o600)
			}
			os.Mkdir(filepath.Join(home, "bin"), 0o700)
			os.WriteFile(filepath.Join(home, "bin", "docker"), []byte(fake), 0o700)
			os.WriteFile(filepath.Join(home, "bin", "sleep"), []byte("#!/bin/sh"), 0o700)
			os.WriteFile(filepath.Join(home, "bin", "crontab"), []byte("#!/bin/sh\necho no crontab >&2; exit 1"), 0o700)
			c := exec.Command("sh", "-c", homeRecover)
			c.Env = append([]string{"HOME=" + home, "PATH=" + filepath.Join(home, "bin") + ":/usr/bin:/bin", "DATABASES=" + x.databases}, x.env...)
			text, e := c.CombinedOutput()
			if (e == nil) != x.ok {
				t.Fatalf("%v\n%s", e, text)
			}
			read := func(n string) string { b, _ := os.ReadFile(filepath.Join(d, n)); return strings.TrimSpace(string(b)) }
			asked, _ := os.ReadFile(filepath.Join(home, "asked"))
			if got := strings.Contains(string(asked), "RENAME") && x.ok; got != x.swapped {
				t.Errorf("databases changed: %v\n%s", got, asked)
			}
			if !x.ok {
				if read(".env.before") == "" || read("compose.before") == "" || read(".kumo-phase") == "" && x.phase != "" || strings.Contains(string(asked), "EXISTS kumo_before") {
					t.Fatalf("it erased what serves to go back\n%s\n%s", text, asked)
				}
				return
			}
			if network := map[string]string{"1": "# kumo:network old", "2": "# kumo:network new"}[x.version]; read("compose.override.yaml") != network || read(".extra.before") != "" {
				t.Fatal("the network of the proxy does not belong to this version", read("compose.override.yaml"))
			}
			if read(".env") != "KUMO_VERSION='"+x.version+"'" || read(".kumo-home") != x.marker || read(".env.before") != "" || read(".kumo-phase") != "" {
				t.Fatalf("version %s, note %s\n%s", read(".env"), read(".kumo-home"), text)
			}
		})
	}
}
