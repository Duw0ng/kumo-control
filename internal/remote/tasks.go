package remote

import (
	"context"
	"encoding/base64"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows has no zones of its own

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrTaskInvalid  = errors.New("invalid task")
	ErrTaskSchedule = errors.New("invalid schedule")
	ErrTaskCron     = errors.New("cron is not installed on this server")
	ErrTaskDenied   = errors.New("this user may not use cron")
	ErrTaskChanged  = errors.New("the scheduled tasks changed meanwhile")
	ErrTaskMissing  = errors.New("that task is no longer there")
	ErrTaskRunning  = errors.New("the task is already running")

	taskID   = regexp.MustCompile(`^[a-f0-9]{12}$`)
	taskLine = regexp.MustCompile(`^(#kumo-paused )?(\S+ \S+ \S+ \S+ \S+) sh "\$HOME/\.kumo/tasks/run" ([a-f0-9]{12})(?: #.*)?$`)
	cronEnv  = regexp.MustCompile(`^\s*[A-Za-z_][A-Za-z0-9_]*\s*=`)
)

// taskRunner is kept next to the tasks. It notes how each one ends, keeps the
// end of its output and does not start one that is still running.
const taskRunner = `#!/bin/sh
# Written by Kumo: runs one scheduled task and notes how it went.
umask 077; d="$HOME/.kumo/tasks"; i="$d/$1"
cd "$HOME" && [ -f "$i.sh" ] || exit 1
if command -v flock >/dev/null 2>&1; then exec 9>"$i.lock"; flock -n 9 || exit 0; fi
PATH="$PATH:/usr/local/bin:/usr/local/sbin:/usr/sbin:/sbin:$HOME/.local/bin"; export PATH
s=$(date +%s); echo "$s $$" >"$i.now"
b=$(command -v bash || echo sh)
{ "$b" "$i.sh" </dev/null 9>&-; echo $? >"$i.code"; } 2>&1 9>&- | tail -c 60000 >"$i.part"
mv "$i.part" "$i.out"; rm -f "$i.now"
echo "$s $(date +%s) $(cat "$i.code")" >>"$i.runs"; rm -f "$i.code"
tail -n 30 "$i.runs" >"$i.part" && mv "$i.part" "$i.runs"
[ -f "$i.sh" ] || rm -f "$i".*
`

const tasksRead = `LC_ALL=C; export LC_ALL; d="$HOME/.kumo/tasks"
command -v crontab >/dev/null 2>&1 || { echo '@missing'; exit 0; }
echo '@user'; id -un
echo '@now'; date +'%s %z'
echo '@zone'; { readlink -f /etc/localtime | sed -n 's#.*/zoneinfo/##p'; cat /etc/timezone; } 2>/dev/null | head -n 1
echo '@active'; for p in /proc/[0-9]*/comm; do read -r n <"$p" && case "$n" in cron|crond|cronie|busybox-cron) echo yes; break;; esac; done 2>/dev/null
echo '@table'; crontab -l 2>/dev/null | base64 | tr -d '\n'; echo
echo '@tasks'; for f in "$d"/*.sh; do [ -f "$f" ] || continue; i=$(basename "$f" .sh)
n=; if [ -f "$d/$i.now" ]; then read -r s p <"$d/$i.now"; kill -0 "$p" 2>/dev/null && n=$s; fi
printf '%s|%s|%s|%s\n' "$i" "$n" "$(tail -n 10 "$d/$i.runs" 2>/dev/null | tr '\n' ',')" "$(base64 <"$f" | tr -d '\n')"; done
`
const tasksSystem = `echo '@system'; for f in /etc/crontab /etc/cron.d/*; do [ -f "$f" ] && [ -r "$f" ] && { grep -E '^[[:space:]]*[0-9*@]' "$f" | head -n 50 | sed "s#^#$f|#"; }; done
echo '@timers'; systemctl show --timestamp=unix '*.timer' -p Id -p NextElapseUSecRealtime -p LastTriggerUSec 2>/dev/null | head -n 400
exit 0`

func (c *connection) tasks(ctx context.Context) (model.Tasks, string, error) {
	out, e := c.command(tasksRead + tasksSystem)
	if e != nil {
		if timedOut(ctx, e) {
			e = ErrTimeout
		}
		return model.Tasks{}, "", e
	}
	return parseTasks(out)
}

func (SSH) Tasks(ctx context.Context, s model.Server, key []byte) (model.Tasks, error) {
	if !s.Terminal {
		return model.Tasks{}, errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return model.Tasks{}, e
	}
	defer c.Close()
	list, _, e := c.tasks(ctx)
	return list, e
}

func parseTasks(out string) (model.Tasks, string, error) {
	l := model.Tasks{Tasks: []model.Task{}, Others: []model.OtherTask{}, Timers: []model.Timer{}}
	if strings.HasPrefix(out, "@missing") {
		return l, "", ErrTaskCron
	}
	p := sections(out)
	l.User, l.Active = strings.TrimSpace(p["user"]), strings.TrimSpace(p["active"]) == "yes"
	stamp, offset, _ := strings.Cut(strings.TrimSpace(p["now"]), " ")
	seconds, e := strconv.ParseInt(stamp, 10, 64)
	raw, bad := base64.StdEncoding.DecodeString(strings.TrimSpace(p["table"]))
	if e != nil || bad != nil {
		return l, "", ErrRemote
	}
	place := time.UTC
	if at, e := time.Parse("-0700", offset); e == nil {
		_, off := at.Zone()
		place = time.FixedZone("", off)
	}
	if l.Zone = strings.TrimSpace(p["zone"]); l.Zone != "" {
		if z, e := time.LoadLocation(l.Zone); e == nil {
			place = z
		}
	}
	if l.Zone == "" {
		l.Zone = "UTC" + offset
	}
	l.Now = time.Unix(seconds, 0).In(place)
	next := func(schedule string) string {
		if c, ok := parseCron(schedule); ok {
			if t := c.next(l.Now); !t.IsZero() {
				return t.Format(time.RFC3339)
			}
		}
		return ""
	}
	notes := map[string][]string{}
	for _, line := range strings.Split(p["tasks"], "\n") {
		if f := strings.Split(line, "|"); len(f) == 4 && taskID.MatchString(f[0]) {
			notes[f[0]] = f[1:]
		}
	}
	table := string(raw)
	for _, line := range strings.Split(table, "\n") {
		line = strings.TrimRight(line, "\r")
		m := taskLine.FindStringSubmatch(line)
		if n := notes[last(m)]; m != nil && n != nil {
			t := model.Task{ID: m[3], Schedule: m[2], Paused: m[1] != "", Runs: parseRuns(n[1])}
			text, _ := base64.StdEncoding.DecodeString(n[2])
			t.Name, t.Command = taskText(string(text))
			t.Since, _ = strconv.ParseInt(n[0], 10, 64)
			if !t.Paused {
				t.Next = next(t.Schedule)
			}
			l.Tasks = append(l.Tasks, t)
		} else if x, ok := otherTask(line, "crontab", false); ok {
			x.Next = next(x.Schedule)
			l.Others = append(l.Others, x)
		}
	}
	for _, line := range strings.Split(p["system"], "\n") {
		file, rest, _ := strings.Cut(line, "|")
		if x, ok := otherTask(rest, file, true); ok {
			x.Next = next(x.Schedule)
			l.Others = append(l.Others, x)
		}
	}
	var timer model.Timer
	for _, line := range append(strings.Split(p["timers"], "\n"), "") {
		k, v, _ := strings.Cut(line, "=")
		n, _ := strconv.ParseInt(strings.TrimPrefix(v, "@"), 10, 64)
		switch k {
		case "Id":
			timer.Name = cleanReason(strings.TrimSuffix(v, ".timer"))
		case "NextElapseUSecRealtime":
			timer.Next = n
		case "LastTriggerUSec":
			timer.Last = n
		case "":
			if timer.Name != "" {
				l.Timers = append(l.Timers, timer)
			}
			timer = model.Timer{}
		}
	}
	return l, table, nil
}

func last(m []string) string {
	if len(m) == 0 {
		return ""
	}
	return m[len(m)-1]
}

func parseRuns(text string) []model.TaskRun {
	runs := []model.TaskRun{}
	for _, r := range strings.Split(text, ",") {
		f := strings.Fields(r)
		if len(f) != 3 {
			continue
		}
		from, e1 := strconv.ParseInt(f[0], 10, 64)
		to, e2 := strconv.ParseInt(f[1], 10, 64)
		code, e3 := strconv.Atoi(f[2])
		if e1 == nil && e2 == nil && e3 == nil {
			runs = append(runs, model.TaskRun{At: from, Seconds: max(0, to-from), Code: code})
		}
	}
	slices.Reverse(runs)
	return runs
}

func taskText(text string) (name, command string) {
	head, command, _ := strings.Cut(text, "\n")
	return cleanReason(strings.TrimPrefix(head, "# ")), strings.TrimSuffix(command, "\n")
}

func otherTask(line, where string, user bool) (x model.OtherTask, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" || line[0] == '#' || cronEnv.MatchString(line) {
		return x, false
	}
	fields := 5
	if line[0] == '@' {
		fields = 1
	}
	rest := line
	parts := []string{}
	for range fields + map[bool]int{true: 1}[user] {
		i := strings.IndexAny(rest, " \t")
		if i < 0 {
			return x, false
		}
		parts, rest = append(parts, rest[:i]), strings.TrimLeft(rest[i:], " \t")
	}
	if user {
		x.User = cleanReason(parts[fields])
	}
	x.Schedule, x.Command, x.Where = cleanReason(strings.Join(parts[:fields], " ")), clip(rest), cleanReason(where)
	return x, rest != ""
}

// ValidTask tidies what was typed and refuses what cron would not understand.
func ValidTask(t *model.TaskChange) error {
	t.Name, t.Schedule = strings.TrimSpace(t.Name), strings.Join(strings.Fields(t.Schedule), " ")
	t.Command = strings.TrimSpace(strings.ReplaceAll(t.Command, "\r\n", "\n"))
	if t.Name == "" || len([]rune(t.Name)) > 60 || cleanReason(t.Name) != t.Name || t.Command == "" || len(t.Command) > 20000 || strings.Contains(t.Command, "\x00") {
		return ErrTaskInvalid
	}
	if m := cronMacros[strings.ToLower(t.Schedule)]; m != "" {
		t.Schedule = m
	}
	if c, ok := parseCron(t.Schedule); !ok || c.next(time.Now()).IsZero() {
		return ErrTaskSchedule
	}
	return nil
}

// changeTable edits only the line of the task and leaves the others as they are.
func changeTable(table, id string, change model.TaskChange) (string, error) {
	// cron reads a percent sign as a new line, and the name is only a reminder.
	line := change.Schedule + ` sh "$HOME/.kumo/tasks/run" ` + id + " # " + strings.ReplaceAll(change.Name, "%", "")
	out, found := []string{}, false
	for _, l := range strings.Split(strings.TrimRight(table, "\n"), "\n") {
		m := taskLine.FindStringSubmatch(l)
		if m == nil || m[3] != id {
			out = append(out, l)
			continue
		}
		found = true
		bare := strings.TrimPrefix(l, "#kumo-paused ")
		switch change.Action {
		case "save":
			out = append(out, m[1]+line)
		case "pause":
			out = append(out, "#kumo-paused "+bare)
		case "resume":
			out = append(out, bare)
		}
	}
	if !found {
		if change.ID != "" {
			return "", ErrTaskMissing
		}
		out = append(out, line)
	}
	return strings.TrimPrefix(strings.Join(out, "\n")+"\n", "\n"), nil
}

func put(text, file string) string {
	return `printf %s ` + base64.StdEncoding.EncodeToString([]byte(text)) + ` | base64 -d >` + file + `.part && mv ` + file + `.part ` + file
}

// ChangeTask makes, edits, pauses, runs or deletes one of Kumo's tasks. id is
// the one for a new task.
func (SSH) ChangeTask(ctx context.Context, s model.Server, key []byte, id string, change model.TaskChange) (model.Tasks, error) {
	var none model.Tasks
	if !s.Terminal {
		return none, errors.New("terminal and files disabled")
	}
	if change.ID != "" {
		id = change.ID
	}
	if !taskID.MatchString(id) || !slices.Contains([]string{"save", "pause", "resume", "run", "delete"}, change.Action) || change.ID == "" && change.Action != "save" {
		return none, ErrTaskInvalid
	}
	if change.Action == "save" {
		if e := ValidTask(&change); e != nil {
			return none, e
		}
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return none, e
	}
	defer c.Close()
	now, table, e := c.tasks(ctx)
	if e != nil {
		return none, e
	}
	i := slices.IndexFunc(now.Tasks, func(t model.Task) bool { return t.ID == id })
	if i < 0 && change.ID != "" {
		return none, ErrTaskMissing
	}
	script := `LC_ALL=C; export LC_ALL; umask 077; d="$HOME/.kumo/tasks"; mkdir -p "$d" && ` + put(taskRunner, `"$d/run"`) + ` || { echo '@failed'; exit 0; }
`
	if change.Action == "run" {
		if now.Tasks[i].Since != 0 {
			return none, ErrTaskRunning
		}
		// Apart from this connection, and without waiting for it to end.
		script += `if command -v setsid >/dev/null 2>&1; then setsid sh "$d/run" ` + id + ` </dev/null >/dev/null 2>&1 & else nohup sh "$d/run" ` + id + ` </dev/null >/dev/null 2>&1 & fi
sleep 1; echo '@done'; exit 0`
	} else {
		next, e := changeTable(table, id, change)
		if e != nil {
			return none, e
		}
		if change.Action == "save" {
			script += put("# "+change.Name+"\n"+change.Command+"\n", `"$d/`+id+`.sh"`) + ` || { echo '@failed'; exit 0; }
`
		}
		if change.Action == "pause" {
			script += `: >"$d/` + id + `.paused"
`
		} else if change.Action == "resume" {
			script += `rm -f "$d/` + id + `.paused"
`
		}
		script += `t=$(crontab -l 2>/dev/null | base64 | tr -d '\n'); [ "$t" = ` + quote(base64.StdEncoding.EncodeToString([]byte(table))) + ` ] || { echo '@changed'; exit 0; }
printf %s "$t" | base64 -d >"$d/crontab.before"
printf %s ` + base64.StdEncoding.EncodeToString([]byte(next)) + ` | base64 -d | crontab - 2>"$d/error" || { grep -qi 'not allowed' "$d/error" && echo '@denied' || echo '@failed'; exit 0; }
`
		if change.Action == "delete" {
			script += `rm -f "$d/` + id + `.sh" "$d/` + id + `.runs" "$d/` + id + `.out" "$d/` + id + `.paused" "$d/` + id + `.lock"
`
		}
		script += `echo '@done'; exit 0`
	}
	out, e := c.command(script)
	if e != nil {
		return none, e
	}
	for mark, failure := range map[string]error{"@changed": ErrTaskChanged, "@denied": ErrTaskDenied, "@failed": ErrRemote} {
		if strings.Contains(out, mark) {
			if change.ID == "" {
				c.command(`rm -f "$HOME/.kumo/tasks/` + id + `.sh"`)
			}
			return none, failure
		}
	}
	after, _, e := c.tasks(ctx)
	return after, e
}

// TaskOutput is the end of what the last run printed.
func (SSH) TaskOutput(ctx context.Context, s model.Server, key []byte, id string) (string, error) {
	if !taskID.MatchString(id) || !s.Terminal {
		return "", ErrTaskInvalid
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return "", e
	}
	defer c.Close()
	out, e := c.command(`f="$HOME/.kumo/tasks/` + id + `"; [ -f "$f.sh" ] || { echo '@missing'; exit 0; }; echo '@output'; cat "$f.out" 2>/dev/null; exit 0`)
	if e != nil {
		return "", e
	}
	text, ok := strings.CutPrefix(out, "@output\n")
	if !ok {
		return "", ErrTaskMissing
	}
	lines := strings.Split(strings.ToValidUTF8(text, "�"), "\n")
	for i := range lines {
		lines[i] = clip(lines[i])
	}
	return strings.Join(lines, "\n"), nil
}

// taskStates reads how the tasks of Kumo ended, for monitoring.
func taskStates(s string, asked bool) []model.TaskState {
	if !asked {
		return nil
	}
	out := []model.TaskState{}
	for _, line := range strings.Split(s, "\n") {
		runs, name, ok := strings.Cut(line, "|")
		if f := strings.Fields(runs); ok && len(f) == 3 {
			code, e := strconv.Atoi(f[2])
			if name = cleanReason(strings.TrimPrefix(name, "# ")); e == nil && name != "" {
				out = append(out, model.TaskState{Name: name, Code: code})
			}
		}
	}
	return out
}
