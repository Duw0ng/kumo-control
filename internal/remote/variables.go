package remote

import (
	"context"
	"encoding/json"
	"errors"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrVariables = errors.New("invalid variables")

	variableName  = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,127}$`)
	profileName   = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,99}$`)
	unsetWarning  = regexp.MustCompile(`^The "([A-Za-z0-9_]+)" variable is not set\.`)
	envAssignment = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=`)
)

const variableProfiles = "COMPOSE_PROFILES"

// envFile is where the values of a project live: the file it was started with
// or the one Compose reads by itself.
func envFile(s model.ComposeSource) string {
	if len(s.EnvFiles) > 0 {
		return s.EnvFiles[len(s.EnvFiles)-1]
	}
	return path.Join(s.Dir, ".env")
}

// variablesScript tells the names that have a value, never the values; only
// the chosen profiles are read.
func variablesScript(command string, s model.ComposeSource) string {
	files := ""
	for _, f := range append(slices.Clone(s.EnvFiles), path.Join(s.Dir, ".env")) {
		if !strings.Contains(files, " "+quote(f)) {
			files += " " + quote(f)
		}
	}
	const name = `[[:space:]]*(export[[:space:]]+)?([A-Za-z_][A-Za-z0-9_]*)[[:space:]]*=[[:space:]]*`
	return `echo '@vars'; ` + command + ` config --variables --format json 2>/dev/null </dev/null | tr -d '\n' | head -c 60000; echo
echo '@set'; for f in` + files + `; do [ -r "$f" ] && sed -nE -e "s/^` + name + `(\"\"|'')?[[:space:]]*\$/\2 empty/p;t" -e 's/^` + name + `.*/\2 set/p' "$f"; done | head -n 500; env | sed -nE 's/^([A-Za-z_][A-Za-z0-9_]*)=.*/\1 set/p'
echo '@profiles'; ` + command + ` config --profiles 2>/dev/null </dev/null | head -n 100
echo '@active'; { [ -z "${COMPOSE_PROFILES:-}" ] || echo "$COMPOSE_PROFILES"; for f in` + files + `; do [ -r "$f" ] && sed -nE 's/^[[:space:]]*(export[[:space:]]+)?COMPOSE_PROFILES[[:space:]]*=[[:space:]]*//p' "$f"; done; } | tail -n 1
`
}

// parseVariables completes the plan and takes out of its warnings what the
// list of variables already says better.
func parseVariables(plan *model.ComposePlan, out string) {
	p := sections(out)
	plan.Variables, plan.Profiles, plan.ActiveProfiles = []model.ComposeVariable{}, []string{}, []string{}
	state := map[string]string{}
	for _, line := range strings.Split(p["set"], "\n") {
		if n, v, ok := strings.Cut(line, " "); ok {
			state[n] = v
		}
	}
	var listed map[string]struct {
		DefaultValue, PresenceValue string
		Required                    bool
	}
	json.Unmarshal([]byte(p["vars"]), &listed)
	warned := map[string]bool{}
	for _, w := range plan.Warnings {
		if m := unsetWarning.FindStringSubmatch(w); m != nil {
			warned[m[1]] = true
		}
	}
	for name, v := range listed {
		if !variableName.MatchString(name) || name == variableProfiles || len(plan.Variables) == 200 {
			continue
		}
		x := model.ComposeVariable{Name: name, Required: v.Required, Default: cleanReason(v.DefaultValue), State: model.VariableMissing}
		switch {
		case state[name] == "set":
			x.State = model.VariableSet
		case state[name] == "empty" && !v.Required:
			x.State = model.VariableEmpty
		case v.Required || warned[name]:
		case v.DefaultValue != "" || v.PresenceValue != "" || plan.Problem == "":
			// Without a warning, the file itself accepts that it is empty.
			x.State = model.VariableDefault
		}
		plan.Variables = append(plan.Variables, x)
	}
	sort.Slice(plan.Variables, func(i, j int) bool { return plan.Variables[i].Name < plan.Variables[j].Name })
	plan.Warnings = slices.DeleteFunc(plan.Warnings, func(w string) bool {
		m := unsetWarning.FindStringSubmatch(w)
		if m == nil {
			return false
		}
		_, known := listed[m[1]]
		return known
	})
	for _, name := range strings.Fields(p["profiles"]) {
		if profileName.MatchString(name) && !slices.Contains(plan.Profiles, name) {
			plan.Profiles = append(plan.Profiles, name)
		}
	}
	sort.Strings(plan.Profiles)
	for _, name := range strings.Split(strings.Trim(strings.TrimSpace(p["active"]), `"'`), ",") {
		if name = strings.TrimSpace(name); name == "*" {
			plan.ActiveProfiles = slices.Clone(plan.Profiles)
		} else if slices.Contains(plan.Profiles, name) && !slices.Contains(plan.ActiveProfiles, name) {
			plan.ActiveProfiles = append(plan.ActiveProfiles, name)
		}
	}
}

func ValidVariables(values map[string]string, profiles []string) error {
	if len(values) == 0 && profiles == nil || len(values) > 200 {
		return ErrVariables
	}
	for name, v := range values {
		if !variableName.MatchString(name) || name == variableProfiles || len(v) > 8192 || strings.ContainsAny(v, "\r\n\x00") {
			return ErrVariables
		}
	}
	for _, p := range profiles {
		if !profileName.MatchString(p) {
			return ErrVariables
		}
	}
	return nil
}

// envLine writes a value so that Compose reads back exactly the same text.
func envLine(name, value string) string {
	if !strings.Contains(value, "'") && !strings.HasSuffix(value, `\`) {
		return name + "='" + value + "'"
	}
	return name + `="` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, `$`, `\$`).Replace(value) + `"`
}

// setEnv changes only the lines of those names and leaves the rest, with its
// comments, as it was. The last assignment is the one Compose uses.
func setEnv(text string, values map[string]string) string {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	if text == "" {
		lines = nil
	}
	left := map[string]string{}
	for k, v := range values {
		left[k] = v
	}
	for i := len(lines) - 1; i >= 0; i-- {
		m := envAssignment.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		if v, ok := left[m[1]]; ok {
			lines[i] = envLine(m[1], v)
			delete(left, m[1])
		}
	}
	names := make([]string, 0, len(left))
	for k := range left {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		lines = append(lines, envLine(k, left[k]))
	}
	return strings.Join(lines, "\n") + "\n"
}

// SetVariables writes values, and the active profiles when profiles is not
// nil, in the project's own file. Nothing is applied.
func (m SSH) SetVariables(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, values map[string]string, profiles []string) error {
	if !s.Terminal {
		return errors.New("terminal and files disabled")
	}
	if e := ValidVariables(values, profiles); e != nil {
		return e
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return e
	}
	_, source, e := composeProject(ctx, c, target)
	c.Close()
	if e != nil {
		return e
	}
	if _, e = composeCommand(target.Project, source); e != nil {
		return e
	}
	all := map[string]string{}
	for k, v := range values {
		all[k] = v
	}
	if profiles != nil {
		all[variableProfiles] = strings.Join(profiles, ",")
	}
	f, e := m.OpenFiles(ctx, s, key)
	if e != nil {
		return e
	}
	defer f.Close()
	file := envFile(source)
	old, e := f.ReadText(file)
	if errors.Is(e, ErrFileMissing) {
		old, e = model.FileText{}, nil
	}
	if e != nil {
		return e
	}
	if old.Revision == "" {
		return f.create(file, []byte(setEnv("", all))) // only for its owner
	}
	_, e = f.SaveText(file, setEnv(old.Text, all), old.Revision)
	return e
}
