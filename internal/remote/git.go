package remote

import (
	"context"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/model"
)

var (
	ErrGitKey  = errors.New("the server could not create the key")
	ErrGitRepo = errors.New("the project does not come from a repository")

	// git@host:path and ssh://user@host:port/path, without anything a shell,
	// Git or ssh could read as an option.
	sshShort = regexp.MustCompile(`^([a-z0-9_][a-z0-9_-]{0,31})@([A-Za-z0-9][A-Za-z0-9.-]{0,252}):([A-Za-z0-9_~][A-Za-z0-9._~/-]{0,400})$`)
	sshLong  = regexp.MustCompile(`^ssh://[a-z0-9_][a-z0-9_-]{0,31}@[A-Za-z0-9][A-Za-z0-9.-]{0,252}(:[0-9]{1,5})?/[A-Za-z0-9_~][A-Za-z0-9._~/-]{0,400}$`)
)

// Published by each service. Other servers are remembered the first time.
const knownHosts = `github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl
gitlab.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIAfuCHKVTjquxvt6CM6tdG4SLp1Btn/nOeHHE5UOzRdf`

func SSHAddress(raw string) bool {
	return (sshShort.MatchString(raw) || sshLong.MatchString(raw)) && !strings.Contains(raw, "..")
}

// GitAddress accepts public https addresses and SSH ones. With private set, an
// https address becomes the SSH one of the same repository.
func GitAddress(raw string, private bool) (string, error) {
	raw = strings.TrimSpace(raw)
	if SSHAddress(raw) {
		return raw, nil
	}
	clean, e := GitURL(raw)
	if e != nil || !private {
		return clean, e
	}
	u, _ := url.Parse(clean)
	clean = "git@" + u.Hostname() + ":" + strings.Trim(u.Path, "/")
	if u.Port() != "" || !SSHAddress(clean) {
		return "", ErrImportURL
	}
	return clean, nil
}

func keyFile(project string) string { return `k="$HOME/.kumo/keys/"` + quote(project) }

// gitAccess makes Git use the project's own key and never ask anything.
func gitAccess(project string) string {
	return keyFile(project) + `
GIT_TERMINAL_PROMPT=0 GIT_ALLOW_PROTOCOL=https:ssh GIT_SSH_COMMAND="ssh -o BatchMode=yes -o ConnectTimeout=15"
[ -f "$k" ] && GIT_SSH_COMMAND="ssh -F /dev/null -i '$k' -o IdentitiesOnly=yes -o BatchMode=yes -o ConnectTimeout=15 -o UserKnownHostsFile='$HOME/.kumo/keys/known_hosts' -o StrictHostKeyChecking=accept-new"
export GIT_TERMINAL_PROMPT GIT_ALLOW_PROTOCOL GIT_SSH_COMMAND
`
}

func keyScript(project string) string {
	script := `umask 077; ` + keyFile(project) + `; mkdir -p "$HOME/.kumo/keys" || exit 0
[ -f "$k" ] || ssh-keygen -q -t ed25519 -N '' -C ` + quote("kumo-"+project) + ` -f "$k" </dev/null >/dev/null 2>&1 || exit 0
h="$HOME/.kumo/keys/known_hosts"; touch "$h"`
	for _, line := range strings.Split(knownHosts, "\n") {
		script += "\ngrep -qxF " + quote(line) + ` "$h" || printf '%s\n' ` + quote(line) + ` >> "$h"`
	}
	return script + "\n" + `ssh-keygen -y -P '' -f "$k" 2>/dev/null; exit 0`
}

// GitKey returns the public half of the key a project uses to read its private
// repository. The private half is created on the server and never leaves it.
func (SSH) GitKey(ctx context.Context, s model.Server, key []byte, project string) (string, error) {
	if !ValidImportName(project) {
		return "", ErrImportName
	}
	if !s.Terminal {
		return "", errors.New("terminal and files disabled")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return "", e
	}
	defer c.Close()
	out, e := c.command(keyScript(project))
	if e != nil {
		return "", e
	}
	fields := strings.Fields(out)
	if len(fields) < 2 || fields[0] != "ssh-ed25519" {
		return "", ErrGitKey
	}
	return fields[0] + " " + fields[1] + " kumo-" + project, nil
}

// gitFolder refuses a folder that only happens to be inside another
// repository, such as a home folder kept in Git.
func gitFolder(dir string) string {
	return `cd ` + quote(dir) + ` 2>/dev/null && command -v git >/dev/null 2>&1 && top=$(git rev-parse --show-toplevel 2>/dev/null) && case "$top" in "$(pwd -P)"|"$(cd "$HOME" && pwd -P)/kumo/"*) true;; *) false;; esac`
}

const commitFormat = `--format='%H%x09%cI%x09%s'`

func statusScript(project, dir string) string {
	return `LC_ALL=C; export LC_ALL
` + gitFolder(dir) + ` || { echo '@none'; exit 0; }
` + gitAccess(project) + `[ -f "$k" ] && echo '@private'
printf '@url %s\n' "$(git config --get remote.origin.url)"
printf '@branch %s\n' "$(git symbolic-ref --short -q HEAD)"
[ "$(git config --get kumo.promoted)" = "$(git rev-parse HEAD 2>/dev/null)" ] && printf '@promoted %s\n' "$(git config --get kumo.base)"
echo '@edited'; git -c core.quotepath=off status --porcelain --untracked-files=no 2>/dev/null | head -n 20 | cut -c4-
` + copiesScript(project, dir) + `echo '@log'; git log -15 ` + commitFormat + ` 2>/dev/null
echo '@heads'; timeout 25 git ls-remote --heads origin </dev/null 2>&1 | head -n 300; exit 0`
}

func parseCommit(line string) (model.GitCommit, bool) {
	p := strings.SplitN(line, "\t", 3)
	if len(p) != 3 || !model.ValidCommit(p[0]) {
		return model.GitCommit{}, false
	}
	return model.GitCommit{ID: p[0], At: cleanReason(p[1]), Subject: cleanReason(p[2])}, true
}

func parseGitStatus(project, out string) (model.GitStatus, error) {
	g := model.GitStatus{Branches: []string{}, Edited: []string{}, Log: []model.GitCommit{}}
	parseCopies(project, out, &g)
	promoted := ""
	section, problem := "", []string{}
	for _, line := range strings.Split(out, "\n") {
		mark, value, _ := strings.Cut(line, " ")
		switch {
		case section == "" && line == "@none":
			return g, ErrGitRepo
		case section == "" && line == "@private":
			g.Private = true
		case section == "" && mark == "@promoted":
			promoted = value
		case section == "" && mark == "@url":
			if clean, e := GitAddress(value, false); e == nil { // others may carry a password
				g.URL = clean
			}
		case section == "" && mark == "@branch":
			g.Branch = cleanReason(value)
		case line == "@edited" && section == "", line == "@copies" && section == "@edited", line == "@log" && section == "@copies", line == "@heads" && section == "@log":
			section = line
		case line == "":
		case section == "@edited":
			g.Edited = append(g.Edited, cleanReason(line))
		case section == "@log":
			if c, ok := parseCommit(line); ok {
				g.Log = append(g.Log, c)
			}
		case section == "@heads":
			id, ref, _ := strings.Cut(line, "\t")
			if name, ok := strings.CutPrefix(ref, "refs/heads/"); ok && model.ValidCommit(id) {
				if branchName.MatchString(name) {
					g.Branches = append(g.Branches, name)
				}
				if name == g.Branch {
					g.Latest = id
				}
			} else if len(problem) < 6 {
				problem = append(problem, cleanReason(line))
			}
		}
	}
	if len(g.Log) == 0 {
		return g, ErrGitRepo
	}
	g.Head = g.Log[0]
	if g.Latest != "" && g.Latest == promoted {
		g.Latest = g.Head.ID // passed from a test copy; the branch has nothing newer
	}
	if len(g.Branches) == 0 {
		g.Problem = strings.Join(problem, "\n")
		if g.Problem == "" {
			g.Problem = "no answer"
		}
	}
	return g, nil
}

// GitStatus asks the repository what is new. It changes nothing.
func (SSH) GitStatus(ctx context.Context, s model.Server, key []byte, project string) (g model.GitStatus, e error) {
	e = withSource(ctx, s, key, project, func(c *connection, source model.ComposeSource) error {
		out, e := c.command(statusScript(project, source.Dir))
		if e != nil {
			if timedOut(ctx, e) {
				return ErrTimeout
			}
			return e
		}
		g, e = parseGitStatus(project, out)
		return e
	})
	return
}

// moveScript changes the folder to the newest commit of a branch, or to a
// commit already downloaded. Files changed by hand are never overwritten: Git
// refuses instead.
func moveScript(target model.ComposeTarget, dir string) string {
	script := `LC_ALL=C; export LC_ALL; { ` + gitFolder(dir) + ` || { echo 'not a repository'; echo '@exit 1'; exit 0; }
` + gitAccess(target.Project)
	if target.Commit != "" {
		if target.From != "" {
			script += fromCopy(target)
		}
		script += `git reset --keep ` + target.Commit + ` </dev/null 2>&1`
	} else {
		script += `now=$(git symbolic-ref --short -q HEAD); b=` + quote(target.Branch) + `; [ -n "$b" ] || b=$now
if [ -z "$b" ]; then echo 'no branch'; false; else
git fetch --no-tags origin "+refs/heads/$b:refs/remotes/origin/$b" </dev/null 2>&1 &&
if [ "$b" = "$now" ]; then if [ "$(git config --get kumo.promoted)" = "$(git rev-parse HEAD)" ]; then git reset --keep "refs/remotes/origin/$b" </dev/null 2>&1; else git merge --ff-only "refs/remotes/origin/$b" </dev/null 2>&1; fi
else git checkout --no-track -B "$b" "refs/remotes/origin/$b" </dev/null 2>&1 && git config "branch.$b.remote" origin && git config "branch.$b.merge" "refs/heads/$b"; fi; fi`
	}
	return script + "\n" + `echo "@exit $?"; } | ` + keepGoing
}

func (SSH) GitMove(ctx context.Context, s model.Server, key []byte, target model.ComposeTarget, out io.Writer) (move model.GitMove, e error) {
	if !s.Control || target.Branch != "" && !branchName.MatchString(target.Branch) || target.Commit != "" && !model.ValidCommit(target.Commit) || target.From != "" && (target.Commit == "" || !ValidImportName(target.From)) {
		return move, ErrGitRepo
	}
	e = withSource(ctx, s, key, target.Project, func(c *connection, source model.ComposeSource) error {
		head := func() (model.GitCommit, error) {
			text, e := c.command(gitFolder(source.Dir) + ` && git log -1 ` + commitFormat + `; exit 0`)
			if e != nil {
				return model.GitCommit{}, e
			}
			commit, ok := parseCommit(strings.TrimSpace(text))
			if !ok {
				return commit, ErrGitRepo
			}
			return commit, nil
		}
		var e error
		if move.From, e = head(); e != nil {
			return e
		}
		if move.Code, e = c.follow(ctx, moveScript(target, source.Dir), out); e != nil {
			return e
		}
		if move.To, e = head(); e != nil {
			return ErrInterrupted
		}
		return nil
	})
	return
}
