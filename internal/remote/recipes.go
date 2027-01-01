package remote

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var exposed = regexp.MustCompile(`(?im)^\s*EXPOSE\s+(\d{1,5})`)

const dockerIgnore = ".git\n.env\n.env.*\nnode_modules\n__pycache__\n.venv\nvenv\nDockerfile\ncompose.yaml\n"

// proposal suggests files for a folder without Compose files. They are shown
// for review and nothing is written until the administrator saves them.
func proposal(name string, files []string, contents map[string]string, busy []string) (kind string, out []model.GeneratedFile, notes []string) {
	has := func(f string) bool { return slices.Contains(files, f) }
	docker, port := "", 0
	notes = []string{}
	switch {
	case has("Dockerfile"):
		kind = "dockerfile"
		if m := exposed.FindStringSubmatch(contents["Dockerfile"]); m != nil {
			fmt.Sscan(m[1], &port)
		} else {
			port = 8080
			notes = append(notes, "port_guessed")
		}
	case has("package.json"):
		kind = "node"
		docker, port, notes = nodeRecipe(contents["package.json"], has)
	case has("requirements.txt") || has("pyproject.toml"):
		kind = "python"
		docker, port, notes = pythonRecipe(contents, has)
	case has("go.mod"):
		kind, port = "go", 8080
		docker = "FROM golang:1.25-alpine AS build\nWORKDIR /src\nCOPY . .\nRUN CGO_ENABLED=0 go build -o /app .\n\nFROM alpine:3\nCOPY --from=build /app /app\nUSER nobody\nEXPOSE 8080\nCMD [\"/app\"]\n"
		notes = append(notes, "port_guessed")
	case has("index.php"):
		kind, port = "php", 80
		docker = "FROM php:8.4-apache\nCOPY . /var/www/html/\nEXPOSE 80\n"
		notes = append(notes, "php_extensions")
	case has("index.html"):
		kind, port = "static", 80
		docker = "FROM nginx:stable-alpine\nCOPY . /usr/share/nginx/html\nEXPOSE 80\n"
	default:
		return "unknown", []model.GeneratedFile{}, []string{"not_recognized"}
	}
	if docker != "" {
		out = append(out, model.GeneratedFile{Name: "Dockerfile", Text: docker})
		if !has(".dockerignore") {
			out = append(out, model.GeneratedFile{Name: ".dockerignore", Text: dockerIgnore})
		}
	}
	hostPort := port
	if port < 1024 {
		hostPort = 8080
	}
	for hostPort < 65535 && slices.Contains(busy, strconv.Itoa(hostPort)) {
		hostPort++
	}
	env := ""
	if has(".env") {
		env = "    env_file: .env\n"
	}
	return kind, append(out, model.GeneratedFile{Name: "compose.yaml", Text: fmt.Sprintf("services:\n  app:\n    build: .\n    restart: unless-stopped\n%s    ports:\n      - \"127.0.0.1:%d:%d\"\n", env, hostPort, port)}), notes
}

func nodeRecipe(raw string, has func(string) bool) (string, int, []string) {
	var p struct {
		Scripts                       map[string]string
		Dependencies, DevDependencies map[string]string
	}
	notes := []string{}
	if json.Unmarshal([]byte(raw), &p) != nil {
		notes = append(notes, "package_unreadable")
	}
	copyList, install, run := "package*.json", "npm install", "npm run"
	switch {
	case has("pnpm-lock.yaml"):
		copyList, install, run = "package.json pnpm-lock.yaml", "corepack enable && pnpm install --frozen-lockfile", "corepack pnpm run"
	case has("yarn.lock"):
		copyList, install, run = "package.json yarn.lock", "corepack enable && yarn install", "corepack yarn run"
	case has("package-lock.json"):
		install = "npm ci"
	}
	base := "FROM node:lts-alpine"
	steps := "\nWORKDIR /app\nCOPY " + copyList + " ./\nRUN " + install + "\nCOPY . .\n"
	build := p.Scripts["build"] != ""
	_, vite := p.DevDependencies["vite"]
	if _, dep := p.Dependencies["vite"]; dep {
		vite = true
	}
	if p.Scripts["start"] == "" && build && vite {
		return base + " AS build" + steps + "RUN " + run + " build\n\nFROM nginx:stable-alpine\nCOPY --from=build /app/dist /usr/share/nginx/html\nEXPOSE 80\n", 80, notes
	}
	if build {
		steps += "RUN " + run + " build\n"
	}
	if p.Scripts["start"] == "" {
		notes = append(notes, "no_start")
	}
	return base + steps + "ENV NODE_ENV=production PORT=3000 HOST=0.0.0.0\nEXPOSE 3000\nCMD [\"npm\", \"start\"]\n", 3000, append(notes, "port_guessed")
}

func pythonRecipe(contents map[string]string, has func(string) bool) (string, int, []string) {
	needs := strings.ToLower(contents["requirements.txt"] + contents["pyproject.toml"])
	module := "main"
	for _, m := range []string{"main", "app", "server", "bot"} {
		if has(m + ".py") {
			module = m
			break
		}
	}
	notes := []string{"command_guessed"}
	command, port := fmt.Sprintf(`["python", "%s.py"]`, module), 8000
	switch {
	case has("manage.py"):
		command = `["python", "manage.py", "runserver", "0.0.0.0:8000"]`
		notes = append(notes, "django_dev")
	case strings.Contains(needs, "uvicorn") || strings.Contains(needs, "fastapi"):
		command = fmt.Sprintf(`["uvicorn", "%s:app", "--host", "0.0.0.0", "--port", "8000"]`, module)
	case strings.Contains(needs, "flask"):
		command = fmt.Sprintf(`["flask", "--app", "%s", "run", "--host", "0.0.0.0", "--port", "8000"]`, module)
	}
	install := "COPY requirements.txt ./\nRUN pip install --no-cache-dir -r requirements.txt\nCOPY . .\n"
	if !has("requirements.txt") {
		install = "COPY . .\nRUN pip install --no-cache-dir .\n"
	}
	return "FROM python:3-slim\nWORKDIR /app\nENV PYTHONUNBUFFERED=1\n" + install + fmt.Sprintf("EXPOSE %d\nCMD %s\n", port, command), port, notes
}

// composeRisks reads the settled configuration. It never returns values of
// environment variables, only what gives a container power or exposure.
func composeRisks(raw string) ([]model.ComposeRisk, bool) {
	var c struct {
		Services map[string]struct {
			Privileged  bool
			NetworkMode string `json:"network_mode"`
			Pid         string
			Restart     string
			CapAdd      []string `json:"cap_add"`
			Volumes     []struct{ Type, Source, Target string }
			Ports       []struct {
				HostIP    string `json:"host_ip"`
				Published any
				Protocol  string
			}
		}
	}
	if json.Unmarshal([]byte(raw), &c) != nil {
		return nil, false
	}
	out := []model.ComposeRisk{}
	names := []string{}
	for n := range c.Services {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		s := c.Services[n]
		add := func(code, detail string) {
			out = append(out, model.ComposeRisk{Service: cleanReason(n), Code: code, Detail: cleanReason(detail)})
		}
		if s.Privileged {
			add("privileged", "")
		}
		if s.NetworkMode == "host" {
			add("host_network", "")
		}
		if s.Pid == "host" {
			add("host_pid", "")
		}
		for _, x := range s.CapAdd {
			if x = strings.TrimPrefix(strings.ToUpper(x), "CAP_"); x == "ALL" || x == "SYS_ADMIN" || x == "SYS_PTRACE" || x == "SYS_MODULE" {
				add("capability", x)
			}
		}
		for _, v := range s.Volumes {
			if v.Type != "bind" {
				continue
			}
			switch clean := strings.TrimRight(v.Source, "/"); {
			case strings.HasSuffix(clean, "docker.sock"):
				add("docker_socket", "")
			case clean == "" || slices.Contains([]string{"/etc", "/root", "/home", "/var", "/usr", "/boot", "/proc", "/sys", "/dev"}, clean) || strings.HasSuffix(clean, "/.ssh"):
				add("host_folder", v.Source)
			}
		}
		for _, p := range s.Ports {
			if published := fmt.Sprint(p.Published); p.Published != nil && published != "" && published != "0" && (p.HostIP == "" || p.HostIP == "0.0.0.0" || p.HostIP == "::") {
				add("public_port", published+"/"+p.Protocol)
			}
		}
		if s.Restart == "" || s.Restart == "no" {
			add("no_restart", "")
		}
	}
	return out, true
}

func composeBuilds(raw string) bool {
	var c struct {
		Services map[string]struct{ Build any }
	}
	json.Unmarshal([]byte(raw), &c)
	for _, s := range c.Services {
		if s.Build != nil {
			return true
		}
	}
	return false
}
