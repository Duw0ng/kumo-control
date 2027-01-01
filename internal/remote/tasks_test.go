package remote

import (
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestCronNext(t *testing.T) {
	zone, e := time.LoadLocation("America/Argentina/Buenos_Aires")
	if e != nil {
		t.Fatal(e)
	}
	now := time.Date(2026, 12, 31, 21, 12, 30, 0, zone) // Thursday
	for schedule, want := range map[string]string{
		"*/5 * * * *":      "2026-12-31 21:15",
		"0 3 * * *":        "2027-01-01 03:00",
		"@daily":           "2027-01-01 00:00",
		"30 4 * * 1-5":     "2027-01-01 04:30",
		"0 9 * * sun":      "2027-01-03 09:00",
		"0 9 * * 7":        "2027-01-03 09:00",
		"0 0 29 2 *":       "2028-02-29 00:00",
		"0 0 13 * 5":       "2027-01-01 00:00", // either of them
		"0 0 */2 * 1":      "",                 // checked below
		"15,45 22 * dec *": "2026-12-31 22:15",
	} {
		c, ok := parseCron(schedule)
		if !ok {
			t.Error("refused", schedule)
			continue
		}
		if got := c.next(now).Format("2006-01-02 15:04"); want != "" && got != want {
			t.Errorf("%s: %s, want %s", schedule, got, want)
		}
	}
	// A field that starts with * and the week: both must agree.
	c, _ := parseCron("0 0 */2 * 1")
	if x := c.next(now); x.Weekday() != time.Monday || x.Day()%2 != 1 {
		t.Error(x)
	}
	for _, bad := range []string{"", "* * * *", "60 * * * *", "* 24 * * *", "* * 0 * *", "*/0 * * * *", "5/10 * * * *", "1-70 * * * *", "9-3 * * * *", "* * * * * *", "a * * * *", "-1 * * * *", "+1 * * * *", "@reboot", "* * * foo *", "1, * * * *"} {
		if _, ok := parseCron(bad); ok {
			t.Error("accepted", bad)
		}
	}
	if c, _ := parseCron("0 0 31 2 *"); !c.next(now).IsZero() {
		t.Error("the 31st of February")
	}
}

// A day the clocks go forward has no 2:30.
func TestCronSummerTime(t *testing.T) {
	zone, _ := time.LoadLocation("Europe/Madrid")
	c, _ := parseCron("30 2 * * *")
	if got := c.next(time.Date(2027, 3, 27, 12, 0, 0, 0, zone)).Format("01-02 15:04"); got != "03-29 02:30" {
		t.Error(got)
	}
}

func TestTableKeepsTheRest(t *testing.T) {
	table := "MAILTO=x\n# mine\n0 1 * * * /home/u/a.sh\n"
	id := "0123456789ab"
	one, e := changeTable(table, id, model.TaskChange{Action: "save", Name: "50% off", Schedule: "0 3 * * *"})
	want := table + `0 3 * * * sh "$HOME/.kumo/tasks/run" ` + id + " # 50 off\n"
	if e != nil || one != want {
		t.Fatalf("%q %v", one, e)
	}
	change := func(from, action string) string {
		t.Helper()
		out, e := changeTable(from, id, model.TaskChange{ID: id, Action: action, Name: "b", Schedule: "1 1 * * *"})
		if e != nil {
			t.Fatal(e)
		}
		return out
	}
	paused := change(one, "pause")
	if !strings.Contains(paused, "#kumo-paused 0 3 * * * sh") || change(paused, "pause") != paused || change(paused, "resume") != one {
		t.Fatal(paused)
	}
	if edited := change(paused, "save"); !strings.Contains(edited, "#kumo-paused 1 1 * * * sh") {
		t.Fatal(edited)
	}
	if change(one, "delete") != table {
		t.Fatal("delete")
	}
	if _, e := changeTable(table, id, model.TaskChange{ID: id, Action: "pause"}); !errors.Is(e, ErrTaskMissing) {
		t.Fatal(e)
	}
}

func TestParseTasks(t *testing.T) {
	id := "0123456789ab"
	b := base64.StdEncoding.EncodeToString
	table := "PATH=/bin\n@reboot /x\n*/5 * * * *\techo hola   mundo\n0 3 * * * sh \"$HOME/.kumo/tasks/run\" " + id + " # copia\n"
	l, raw, e := parseTasks("@user\nubuntu\n@now\n1798762350 -0300\n@zone\nAmerica/Argentina/Buenos_Aires\n@active\nyes\n@table\n" + b([]byte(table)) + "\n@tasks\n" + id + "||1798700000 1798700005 0,1798700100 1798700101 2,|" + b([]byte("# Copia nocturna\ncd x\nls\n")) + "\n@system\n/etc/crontab|17 *\t* * *\troot\tcd / && run-parts --report /etc/cron.hourly\n@timers\nLastTriggerUSec=@1798700000\nNextElapseUSecRealtime=@1798790000\nId=apt-daily.timer\n\nNextElapseUSecRealtime=\nLastTriggerUSec=n/a\nId=x.timer\n")
	if e != nil || raw != table || l.User != "ubuntu" || !l.Active || len(l.Tasks) != 1 || len(l.Others) != 3 || len(l.Timers) != 2 {
		t.Fatalf("%+v %v", l, e)
	}
	x := l.Tasks[0]
	if x.Name != "Copia nocturna" || x.Command != "cd x\nls" || x.Next != "2027-01-01T03:00:00-03:00" || len(x.Runs) != 2 || x.Runs[0].Code != 2 || x.Runs[1].Seconds != 5 {
		t.Errorf("%+v", x)
	}
	if o := l.Others[1]; o.Command != "echo hola   mundo" || o.Schedule != "*/5 * * * *" || o.Next == "" {
		t.Errorf("%+v", o)
	}
	if o := l.Others[2]; o.User != "root" || o.Where != "/etc/crontab" || !strings.HasPrefix(o.Command, "cd / &&") {
		t.Errorf("%+v", o)
	}
	if l.Timers[0] != (model.Timer{Name: "apt-daily", Next: 1798790000, Last: 1798700000}) {
		t.Errorf("%+v", l.Timers)
	}
	if _, _, e := parseTasks("@missing\n"); !errors.Is(e, ErrTaskCron) {
		t.Error(e)
	}
}

// The runner is real: what it notes is what Kumo shows.
func TestRunner(t *testing.T) {
	if _, e := exec.LookPath("flock"); e != nil {
		t.Skip("no flock")
	}
	home := t.TempDir()
	dir := filepath.Join(home, ".kumo", "tasks")
	os.MkdirAll(dir, 0o700)
	id := "0123456789ab"
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	write("run", taskRunner)
	run := func() {
		c := exec.Command("sh", filepath.Join(dir, "run"), id)
		c.Env = append(os.Environ(), "HOME="+home)
		c.Run()
	}
	write(id+".sh", "# x\npwd; echo mal >&2; echo '100%'; exit 7\n")
	run()
	if got := read(id + ".out"); got != home+"\nmal\n100%\n" {
		t.Errorf("%q", got)
	}
	if runs := parseRuns(strings.ReplaceAll(read(id+".runs"), "\n", ",")); len(runs) != 1 || runs[0].Code != 7 {
		t.Error(runs)
	}
	write(id+".sh", "# x\nsleep 1\n")
	done := make(chan bool)
	go func() { run(); done <- true }()
	time.Sleep(300 * time.Millisecond)
	run() // it is still running: nothing happens
	<-done
	if n := strings.Count(read(id+".runs"), "\n"); n != 2 {
		t.Error("runs", n)
	}
	write(id+".sh", "# x\nhead -c 200000 /dev/zero | tr '\\0' a\n")
	run()
	if n := len(read(id + ".out")); n != 60000 {
		t.Error("output", n)
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*"))
	if len(left) != 5 { // run, sh, out, runs, lock
		t.Error(left)
	}
}

func TestValidTask(t *testing.T) {
	good := model.TaskChange{Name: " a ", Schedule: " 0  3 * * * ", Command: "ls\r\npwd\n"}
	if e := ValidTask(&good); e != nil || good.Name != "a" || good.Schedule != "0 3 * * *" || good.Command != "ls\npwd" {
		t.Errorf("%+v %v", good, e)
	}
	for _, bad := range []model.TaskChange{{Schedule: "0 3 * * *", Command: "x"}, {Name: "a\nb", Schedule: "0 3 * * *", Command: "x"}, {Name: "a", Schedule: "0 3 * * *"}, {Name: "a", Schedule: "0 0 31 2 *", Command: "x"}, {Name: "a", Schedule: "0 3 * * *\n* * * * * rm", Command: "x"}} {
		if ValidTask(&bad) == nil {
			t.Errorf("%+v", bad)
		}
	}
}
