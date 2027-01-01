package remote

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

const (
	labelWorkingDir  = "com.docker.compose.project.working_dir"
	labelConfigFiles = "com.docker.compose.project.config_files"
	labelEnvFile     = "com.docker.compose.project.environment_file"
)

var (
	ErrComposeSource  = errors.New("the project files cannot be determined")
	ErrComposeMissing = errors.New("the project files are not readable on the server")
	ErrComposeTool    = errors.New("docker compose is not available to the SSH user")
	ErrComposeOutput  = errors.New("docker compose gave an answer Kumo does not understand")

	projectName   = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,199}$`)
	composeLine   = regexp.MustCompile(`^(?:DRY-RUN MODE -)?\s*Container (\S+)\s+([A-Z]\S*)$`)
	composeNotice = regexp.MustCompile(`level=warning msg=("(?:[^"\\]|\\.)*")`)
	composeMark   = regexp.MustCompile(`(?m)^@(exit|files|missing|tool|imported|git)( .*)?$`)
)

func composeSource(labels map[string]string) model.ComposeSource {
	split := func(v string) []string {
		out := []string{}
		for _, f := range strings.Split(v, ",") {
			if f != "" {
				out = append(out, f)
			}
		}
		return out
	}
	return model.ComposeSource{Dir: labels[labelWorkingDir], Files: split(labels[labelConfigFiles]), EnvFiles: split(labels[labelEnvFile])}
}

// quote makes one argument of a POSIX shell out of any text.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// composeCommand repeats how the project was created. Labels are written by
// whoever created the containers, so nothing in them is trusted.
func composeCommand(project string, s model.ComposeSource) (string, error) {
	if !projectName.MatchString(project) || len(s.Files) == 0 {
		return "", ErrComposeSource
	}
	for _, p := range slices.Concat([]string{s.Dir}, s.Files, s.EnvFiles) {
		if !strings.HasPrefix(p, "/") || len(p) > 4096 || strings.ContainsAny(p, "\x00\r\n") {
			return "", ErrComposeSource
		}
	}
	command := "docker compose -p " + quote(project) + " --project-directory " + quote(s.Dir)
	for _, f := range s.Files {
		command += " -f " + quote(f)
	}
	for _, f := range s.EnvFiles {
		command += " --env-file " + quote(f)
	}
	return command, nil
}

// planScript changes nothing: --dry-run is Compose's own simulation.
func planScript(command string, s model.ComposeSource) string {
	files := ""
	for _, f := range slices.Concat(s.Files, s.EnvFiles) {
		files += " " + quote(f)
	}
	return `LC_ALL=C; export LC_ALL
docker compose version >/dev/null 2>&1 || { echo '@tool'; exit 0; }
for f in` + files + `; do [ -r "$f" ] && [ -f "$f" ] || { echo '@missing'; exit 0; }; done
` + command + ` up -d --dry-run </dev/null 2>&1; echo "@exit $?"
echo '@files'; cat --` + files + ` | sha256sum
` + variablesScript(command, s) + `d=` + quote(s.Dir) + `; case "$d/" in "$HOME/kumo/"*) echo '@imported';; esac; (` + gitFolder(s.Dir) + `) && echo '@git'
echo '@config'; ` + command + ` config --format json 2>/dev/null </dev/null | head -c 180000`
}

// runScript keeps going if Kumo disconnects: tee ignores the broken pipe, so
// Compose never sees it and does not stop halfway.
func runScript(command, action string, s model.ComposeSource, project string) string {
	run := command + " up -d"
	switch action {
	case model.JobPull:
		run = command + " pull"
	case model.JobRebuild, model.JobUpdate, model.JobRelease: // GitMove came before
		run = command + " up -d --build"
	case jobReplace:
		run = command + " up -d --build --force-recreate"
	case model.JobDown:
		run = command + " down" // volumes stay
	}
	keep := ""
	if model.ComposeSets(action) || action == jobReplace {
		keep = `[ "$code" = 0 ] && ` + keepScript(project, s) + "\n"
	}
	return "LC_ALL=C; export LC_ALL; { " + run + " </dev/null 2>&1; code=$?\n" + keep + `echo "@exit $code"; } | ` + keepGoing
}

// jobReplace is an update or a release whose files came in an archive.
const jobReplace = "replace"

const keepGoing = `(trap '' PIPE HUP; exec tee /dev/null)`

// parsePlan reads Compose's lines. containers are the ones that exist now.
func parsePlan(project, out string, containers []model.ProjectContainer, choices map[string]bool) (model.ComposePlan, error) {
	plan := model.ComposePlan{Project: project, Changes: []model.ComposeChange{}, Warnings: []string{}}
	marks := map[string]string{}
	for _, m := range composeMark.FindAllStringSubmatch(out, -1) {
		marks[m[1]] = strings.TrimSpace(m[2])
	}
	if _, ok := marks["tool"]; ok {
		return plan, ErrComposeTool
	}
	if _, ok := marks["missing"]; ok {
		return plan, ErrComposeMissing
	}
	exit, ok := marks["exit"]
	out, config, _ := strings.Cut(out, "\n@config\n")
	body, files, found := strings.Cut(out, "\n@files\n")
	_, plan.Imported = marks["imported"]
	_, plan.Git = marks["git"]
	plan.Risks, plan.Reviewed = composeRisks(config)
	plan.Builds = composeBuilds(config)
	if !ok || !found {
		return plan, ErrComposeOutput
	}
	lines := []string{}
	found = false
	change := map[string]string{}
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "@") {
			continue
		}
		if m := composeNotice.FindStringSubmatch(line); m != nil {
			text, e := strconv.Unquote(m[1])
			if e != nil {
				text = m[1]
			}
			if !strings.HasPrefix(text, "Found orphan containers") { // listed on its own
				plan.Warnings = append(plan.Warnings, cleanReason(text))
			}
			continue
		}
		if i := strings.Index(line, "exists but doesn't match configuration"); i > 0 {
			// Compose asks here; without an answer it keeps the data.
			plan.Warnings = append(plan.Warnings, model.WarningKept+strings.Trim(strings.TrimPrefix(cleanReason(line[:i]), "Volume "), `" `))
			_, line, _ = strings.Cut(line, "(data will be lost)?")
			line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "(y/N)"))
		}
		if m := composeLine.FindStringSubmatch(line); m != nil {
			found = true
			next, old := "", change[m[1]]
			switch m[2] {
			case "Recreate", "Recreated":
				next = model.ComposeRecreate
			case "Create", "Creating", "Created":
				next = model.ComposeCreate
			case "Start", "Starting", "Started":
				next = model.ComposeStart
			case "Running":
				next = model.ComposeSame
			}
			if next != "" && (old == "" || old == model.ComposeSame || old == model.ComposeStart && next != model.ComposeSame) {
				change[m[1]] = next
			}
			continue
		}
		lines = append(lines, cleanReason(line))
	}
	if exit != "0" {
		plan.Problem = strings.Join(lines[max(0, len(lines)-12):], "\n")
		if plan.Problem == "" {
			plan.Problem = "exit " + cleanReason(exit)
		}
	} else if !found {
		return plan, ErrComposeOutput
	}
	ids := []string{}
	parseVariables(&plan, files)
	files, _, _ = strings.Cut(files, "\n")
	for _, c := range containers {
		name := c.State.Name
		if c.OneOff {
			continue
		}
		ids = append(ids, c.ID)
		what, ok := change[name]
		if !ok {
			// Recreating the container under a temporary name still reports the
			// final one, so a silent container belongs to no active service.
			what = model.ComposeOrphan
		}
		delete(change, name)
		if plan.Problem == "" {
			plan.Changes = append(plan.Changes, model.ComposeChange{Name: name, Service: c.Service, Change: what, State: c.State.Status, Protected: model.IsProtected(choices, name, c.State.Image), StopTimeout: c.State.StopTimeout})
		}
	}
	for name, what := range change {
		if plan.Problem == "" {
			plan.Changes = append(plan.Changes, model.ComposeChange{Name: cleanReason(name), Change: what})
		}
	}
	rank := []string{model.ComposeRecreate, model.ComposeCreate, model.ComposeStart, model.ComposeSame, model.ComposeOrphan}
	sort.Slice(plan.Changes, func(i, j int) bool {
		a, b := plan.Changes[i], plan.Changes[j]
		if a.Change != b.Change {
			return slices.Index(rank, a.Change) < slices.Index(rank, b.Change)
		}
		return a.Name < b.Name
	})
	sort.Strings(ids)
	raw, _ := json.Marshal([]any{project, plan.Changes, plan.Warnings, ids, strings.TrimSpace(files)})
	sum := sha256.Sum256(raw)
	plan.Revision = hex.EncodeToString(sum[:16])
	return plan, nil
}

// ComposePlan simulates applying the project's files as they are now.
func (m SSH) ComposePlan(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, choices map[string]bool) (model.ComposePlan, error) {
	project := target.Project
	var none model.ComposePlan
	if !s.Terminal {
		return none, errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return none, e
	}
	defer c.Close()
	containers, source, e := composeProject(ctx, c, target)
	if e != nil {
		return none, e
	}
	command, e := composeCommand(project, source)
	if e != nil {
		return none, e
	}
	out, e := c.command(planScript(command, source))
	if e != nil {
		if timedOut(ctx, e) {
			return none, ErrTimeout
		}
		return none, e
	}
	plan, e := parsePlan(project, out, containers, choices)
	plan.Source = source
	return plan, e
}

func composeProject(ctx context.Context, c *connection, target model.ComposeTarget) ([]model.ProjectContainer, model.ComposeSource, error) {
	var source model.ComposeSource
	d, e := newDocker(ctx, c.client)
	if e != nil {
		return nil, source, e
	}
	defer d.close()
	containers, e := d.project(ctx, target.Project)
	if e != nil {
		return nil, source, e
	}
	first := true
	for _, x := range containers {
		if x.OneOff {
			continue
		}
		if first {
			source, first = x.Source, false
		} else if longer, same := sameSource(source, x.Source); same {
			source = longer
		} else {
			return nil, source, ErrComposeSource // created from different places
		}
	}
	if first {
		source, e = importedSource(c, target)
	}
	if e == nil {
		source, e = joined(c, source)
	}
	return containers, source, e
}

// importedSource finds the files of a project that has no containers yet.
func importedSource(c *connection, target model.ComposeTarget) (model.ComposeSource, error) {
	var none model.ComposeSource
	if !ValidImportName(target.Project) || target.File != "" && !model.ValidComposeFile(target.File) {
		return none, ErrComposeSource
	}
	options := composeNames
	if target.File != "" {
		options = []string{target.File}
	}
	script := `cd "$HOME/kumo/"` + quote(target.Project) + ` 2>/dev/null || exit 0; printf '%s\n' "$PWD"; for f in`
	for _, f := range options {
		script += " " + quote(f)
	}
	out, e := c.command(script + `; do [ -f "$f" ] && { printf '%s\n' "$f"; break; }; done; exit 0`)
	if e != nil {
		return none, e
	}
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
	if len(lines) != 2 {
		return none, ErrComposeSource
	}
	file := path.Join(lines[0], lines[1])
	return model.ComposeSource{Dir: path.Dir(file), Files: []string{file}, EnvFiles: []string{}}, nil
}

// RunCompose applies or pulls and returns Compose's exit code. The output goes
// to out as it appears.
func (SSH) RunCompose(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, action string, out io.Writer) (int, error) {
	if !s.Terminal || !s.Control || !model.ComposeJob(action) || action == model.JobMove || action == model.JobHome {
		return 0, errors.New("compose not allowed")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return 0, e
	}
	defer c.Close()
	_, source, e := composeProject(ctx, c, target)
	if e != nil {
		return 0, e
	}
	command, e := composeCommand(target.Project, source)
	if e != nil {
		return 0, e
	}
	if target.Upload != "" || target.Back != "" {
		// A program that reads its files from the folder would go on with the old ones.
		return c.follow(ctx, runScript(command, jobReplace, source, target.Project), out)
	}
	return c.follow(ctx, runScript(command, action, source, target.Project), out)
}

// ErrInterrupted: the command was sent, but its end was not seen.
var ErrInterrupted = errors.New("connection lost during the operation")

// exitReader passes the output on, holding back the last line with the code.
type exitReader struct {
	out  io.Writer
	line []byte
	last string
}

func (r *exitReader) Write(p []byte) (int, error) {
	r.line = append(r.line, p...)
	for {
		i := slices.Index(r.line, '\n')
		if i < 0 {
			break
		}
		line := r.line[:i+1]
		if s, ok := strings.CutPrefix(string(line), "@exit "); ok {
			r.last = strings.TrimSpace(s)
		} else {
			r.out.Write(line)
		}
		r.line = r.line[i+1:]
	}
	if len(r.line) > 64*1024 {
		r.out.Write(r.line)
		r.line = nil
	}
	return len(p), nil
}
func (r *exitReader) code() (int, bool) {
	n, e := strconv.Atoi(r.last)
	return n, e == nil
}
