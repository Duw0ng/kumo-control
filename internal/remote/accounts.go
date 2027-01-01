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

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

var (
	ErrUserName  = errors.New("invalid user name")
	ErrUserKey   = errors.New("that is not a public SSH key")
	ErrUserTaken = errors.New("that user already exists")
	ErrUserGone  = errors.New("that user or key is no longer there")
	ErrUserCore  = errors.New("Kumo enters with that user or key, or it is the one of the system")
	ErrUserBusy  = errors.New("that user has programs running")
	ErrUserFail  = errors.New("the server refused the change")

	linuxName = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}$`)
)

const accountsHead = `LC_ALL=C; export LC_ALL; PATH=$PATH:/usr/sbin:/sbin
if [ "$(id -u)" = 0 ]; then S=; elif sudo -n true >/dev/null 2>&1; then S='sudo -n'; else echo '@sudo'; exit 0; fi
`
const accountsRead = accountsHead + `echo "@me $(id -un)"
getent passwd | while IFS=: read -r n p u g c h s; do
case "$u" in ''|*[!0-9]*) continue;; esac
{ [ "$u" = 0 ] || { [ "$u" -ge 1000 ] && [ "$u" -lt 65000 ]; }; } || continue
case "$s" in */nologin|*/false) continue;; esac
a=; $S test -f "/etc/sudoers.d/kumo-$n" </dev/null && a=1
printf '@user|%s|%s|%s|%s|%s|%s|%s\n' "$n" "$u" "$h" "$(id -Gn "$n" 2>/dev/null)" "$($S getent shadow "$n" </dev/null 2>/dev/null | cut -d: -f8)" "$a" "$($S head -c 60000 "$h/.ssh/authorized_keys" </dev/null 2>/dev/null | base64 | tr -d '\n')"
done; exit 0`

// account keeps what the answer does not show.
type account struct {
	model.LinuxUser
	file string // authorized_keys, as it is
	made bool   // its permission was given by Kumo
}

func (c *connection) accounts(ctx context.Context, kumo string, now time.Time) ([]account, error) {
	out, e := c.command(accountsRead)
	if e != nil {
		if timedOut(ctx, e) {
			e = ErrTimeout
		}
		return nil, e
	}
	return parseAccounts(out, kumo, now)
}

func parseAccounts(out, kumo string, now time.Time) ([]account, error) {
	list, me := []account{}, ""
	for _, line := range strings.Split(out, "\n") {
		if line == "@sudo" {
			return nil, ErrServiceSudo
		}
		if x, ok := strings.CutPrefix(line, "@me "); ok {
			me = x
		}
		f := strings.Split(line, "|")
		if len(f) != 8 || f[0] != "@user" {
			continue
		}
		uid, e := strconv.Atoi(f[2])
		raw, bad := base64.StdEncoding.DecodeString(f[7])
		if e != nil || bad != nil {
			continue
		}
		groups := strings.Fields(f[4])
		has := func(names ...string) bool {
			return slices.ContainsFunc(names, func(n string) bool { return slices.Contains(groups, n) })
		}
		a := account{file: string(raw), made: f[6] == "1"}
		a.LinuxUser = model.LinuxUser{Name: cleanReason(f[1]), UID: uid, Home: cleanReason(f[3]), Admin: uid == 0 || a.made || has("sudo", "wheel", "admin", "root"), Docker: has("docker"), Current: f[1] == me, Keys: []model.LinuxKey{}}
		if days, e := strconv.ParseInt(f[5], 10, 64); e == nil && days >= 0 && days <= now.Unix()/86400 {
			a.Locked = true
		}
		for _, k := range strings.Split(a.file, "\n") {
			if key, comment, _, _, e := ssh.ParseAuthorizedKey([]byte(k)); e == nil {
				print := ssh.FingerprintSHA256(key)
				a.Keys = append(a.Keys, model.LinuxKey{Type: strings.TrimPrefix(key.Type(), "ssh-"), Comment: cleanReason(comment), Fingerprint: print, Kumo: print == kumo})
			}
		}
		list = append(list, a)
	}
	return list, nil
}

func shown(list []account) []model.LinuxUser {
	out := make([]model.LinuxUser, len(list))
	for i := range list {
		out[i] = list[i].LinuxUser
	}
	return out
}

func ownPrint(key []byte) string {
	if s, e := ssh.ParsePrivateKey(key); e == nil {
		return ssh.FingerprintSHA256(s.PublicKey())
	}
	return ""
}

// LinuxUsers lists the accounts of people and the keys that open them.
func (SSH) LinuxUsers(ctx context.Context, s model.Server, key []byte) ([]model.LinuxUser, error) {
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	list, e := c.accounts(ctx, ownPrint(key), time.Now())
	return shown(list), e
}

// publicKey keeps only the key and its comment: options could run programs.
func publicKey(text string) (string, string, error) {
	text = strings.TrimSpace(text)
	key, comment, options, rest, e := ssh.ParseAuthorizedKey([]byte(text))
	if e != nil || len(options) > 0 || len(strings.TrimSpace(string(rest))) > 0 || strings.ContainsAny(text, "\r\n") || key.Type() == ssh.KeyAlgoDSA {
		return "", "", ErrUserKey
	}
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key)))
	if comment = cleanReason(comment); comment != "" {
		line += " " + comment
	}
	return line, ssh.FingerprintSHA256(key), nil
}

// as runs a script with the permissions of the user it is for. The folder is
// theirs, so an administrator following it could be led somewhere else.
func as(name, script string) string {
	q := quote(script)
	return `if [ "$(id -un)" = ` + name + ` ]; then sh -c ` + q + `; else $S su -s /bin/sh ` + name + ` -c ` + q + `; fi`
}

const fine = ` && echo '@done'; exit 0`

func accountScript(list []account, c model.LinuxChange) (string, error) {
	if !linuxName.MatchString(c.Name) {
		return "", ErrUserName
	}
	i := slices.IndexFunc(list, func(a account) bool { return a.Name == c.Name })
	add := func(line string) string {
		return as(c.Name, `umask 077; cd && mkdir -p .ssh && f=.ssh/authorized_keys && { [ ! -s "$f" ] || [ -z "$(tail -c 1 "$f")" ] || echo >>"$f"; } && printf '%s\n' `+quote(line)+` >>"$f" && chmod 600 "$f"`)
	}
	if c.Action == "create" {
		if i >= 0 {
			return "", ErrUserTaken
		}
		script := `getent passwd ` + c.Name + ` >/dev/null && { echo '@taken'; exit 0; }
undo() { $S userdel -r ` + c.Name + ` >/dev/null 2>&1; $S rm -f /etc/sudoers.d/kumo-` + c.Name + `; exit 0; }
$S useradd -m -s "$(command -v bash || echo /bin/sh)" -p '*' ` + c.Name + ` || exit 0
`
		if c.Admin {
			script += `t=$(mktemp) && printf '%s\n' '` + c.Name + ` ALL=(ALL) NOPASSWD:ALL' >"$t" && $S visudo -cqf "$t" && $S install -m 0440 -o root -g root "$t" /etc/sudoers.d/kumo-` + c.Name + ` || { rm -f "$t"; undo; }; rm -f "$t"
`
		}
		if c.Key != "" {
			line, _, e := publicKey(c.Key)
			if e != nil {
				return "", e
			}
			script += `{ ` + add(line) + `; } || undo
`
		}
		return script + `true` + fine, nil
	}
	if i < 0 {
		return "", ErrUserGone
	}
	a := list[i]
	switch c.Action {
	case "key":
		line, print, e := publicKey(c.Key)
		if e != nil {
			return "", e
		}
		if slices.ContainsFunc(a.Keys, func(k model.LinuxKey) bool { return k.Fingerprint == print }) {
			return `true` + fine, nil
		}
		return add(line) + fine, nil
	case "unkey":
		left, found := []string{}, false
		for _, l := range strings.Split(a.file, "\n") {
			if key, _, _, _, e := ssh.ParseAuthorizedKey([]byte(l)); e == nil && ssh.FingerprintSHA256(key) == c.Key {
				found = true
				continue
			}
			left = append(left, l)
		}
		if !found {
			return "", ErrUserGone
		}
		if slices.ContainsFunc(a.Keys, func(k model.LinuxKey) bool { return k.Fingerprint == c.Key && k.Kumo && a.Current }) {
			return "", ErrUserCore
		}
		b := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
		return as(c.Name, `umask 077; cd && f=.ssh/authorized_keys && [ "$(base64 <"$f" | tr -d '\n')" = `+b(a.file)+` ] && printf %s `+quote(b(strings.Join(left, "\n")))+` | base64 -d >"$f.kumo" && mv "$f.kumo" "$f"`) + fine, nil
	}
	if a.Current || a.UID == 0 {
		return "", ErrUserCore
	}
	switch c.Action {
	case "lock": // the date also closes the door to keys; a locked password does not
		return `$S usermod -e 1970-01-02 ` + c.Name + fine, nil
	case "unlock":
		return `$S usermod -e '' ` + c.Name + fine, nil
	case "delete":
		script := `ps -u ` + c.Name + ` -o pid= 2>/dev/null | grep -q . && { echo '@busy'; exit 0; }; $S userdel ` + c.Name
		if a.made {
			script += ` && $S rm -f /etc/sudoers.d/kumo-` + c.Name
		}
		return script + fine, nil
	}
	return "", ErrUserName
}

// ChangeLinuxUser does one thing and returns the accounts as they are left.
func (SSH) ChangeLinuxUser(ctx context.Context, s model.Server, key []byte, change model.LinuxChange) ([]model.LinuxUser, error) {
	if !s.Control || !s.Terminal {
		return nil, errors.New("change not allowed")
	}
	c, e := connect(ctx, s, key)
	if e != nil {
		return nil, e
	}
	defer c.Close()
	list, e := c.accounts(ctx, ownPrint(key), time.Now())
	if e != nil {
		return nil, e
	}
	script, e := accountScript(list, change)
	if e != nil {
		return nil, e
	}
	out, e := c.command(accountsHead + script)
	switch {
	case e != nil:
		return nil, e
	case strings.Contains(out, "@taken"):
		return nil, ErrUserTaken
	case strings.Contains(out, "@busy"):
		return nil, ErrUserBusy
	case !strings.Contains(out, "@done"):
		return nil, ErrUserFail
	}
	list, e = c.accounts(ctx, ownPrint(key), time.Now())
	return shown(list), e
}
