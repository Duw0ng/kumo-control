package remote

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"hash/crc64"
	"io"
	"regexp"
	"strings"
)

// redisScript asks the server for a complete snapshot, as a replica would, and
// prints it. The password comes from the container's own environment or, when
// it was given in its command, by the input: never in a command line.
const redisLogin = `c=$(command -v redis-cli || command -v valkey-cli) || exit 127; IFS= read -r p; [ -n "$p" ] || p="${REDISCLI_AUTH:-${REDIS_PASSWORD:-${VALKEY_PASSWORD:-}}}"; f="${REDIS_PASSWORD_FILE:-${VALKEY_PASSWORD_FILE:-}}"; [ -n "$p" ] || [ -z "$f" ] || p=$(cat "$f"); if [ -n "$p" ]; then REDISCLI_AUTH=$p; export REDISCLI_AUTH; fi; [ "$("$c" ping 2>/dev/null)" = PONG ] || exit 77; `
const redisScript = redisLogin + `for d in /tmp /data .; do t=$(mktemp "$d/.kumo-XXXXXX" 2>/dev/null) && break; done; [ -n "$t" ] || exit 1; trap "rm -f $t" EXIT; trap "exit 1" HUP INT TERM PIPE; "$c" --rdb "$t" >/dev/null 2>&1 && cat "$t"`

var (
	redisPass = regexp.MustCompile(`--requirepass(?:\s+|=)["']?([^\s"']+)`)
	envName   = regexp.MustCompile(`^\$\{?([A-Za-z_][A-Za-z0-9_]*)\}?$`)
)

// redisPassword finds the password in the command of the container, as Docker
// describes it, including one that names a variable.
func redisPassword(described string) string {
	var c struct{ Entrypoint, Cmd, Env []string }
	if json.Unmarshal([]byte(described), &c) != nil {
		return ""
	}
	words := append(append([]string{}, c.Entrypoint...), c.Cmd...)
	password := ""
	for i, w := range words { // exact when it is an argument of its own
		if w == "--requirepass" && i+1 < len(words) {
			password = words[i+1]
		}
	}
	if password == "" {
		if m := redisPass.FindStringSubmatch(strings.Join(words, " ")); m != nil {
			password = m[1]
		}
	}
	if m := envName.FindStringSubmatch(password); m != nil {
		password = ""
		for _, v := range c.Env {
			if value, ok := strings.CutPrefix(v, m[1]+"="); ok {
				password = value
			}
		}
	}
	if strings.ContainsAny(password, "\r\n") {
		return ""
	}
	return password
}

// redisInput is what the script reads: the password, or an empty line.
func (c *connection) redisInput(ctx context.Context, id string) (io.Reader, error) {
	out, e := c.command("docker inspect --type container --format '{{json .Config}}' " + id)
	if e != nil {
		if timedOut(ctx, e) {
			return nil, ErrTimeout
		}
		return nil, e
	}
	return strings.NewReader(redisPassword(out) + "\n"), nil
}

var jones = crc64.MakeTable(0x95ac9329ac4bc9b5)

// RDB checks a Redis snapshot while it passes: its beginning, its end mark and
// the checksum that Redis itself writes.
type RDB struct {
	head []byte
	hold []byte // last bytes: the end mark and the checksum
	sum  uint64
}

const rdbTail = 8

func (r *RDB) Write(p []byte) (int, error) {
	if n := min(len(p), 9-len(r.head)); n > 0 {
		r.head = append(r.head, p[:n]...)
	}
	n := len(p)
	r.hold = append(r.hold, p...)
	if ready := len(r.hold) - rdbTail - 1; ready > 0 {
		r.add(r.hold[:ready])
		r.hold = append(r.hold[:0], r.hold[ready:]...)
	}
	return n, nil
}

// add is the variant of Redis: neither the start nor the result is inverted.
func (r *RDB) add(p []byte) { r.sum = ^crc64.Update(^r.sum, jones, p) }

func (r *RDB) Complete() bool {
	if len(r.hold) != rdbTail+1 || r.hold[0] != 0xff {
		return false
	}
	magic := strings.HasPrefix(string(r.head), "REDIS") || strings.HasPrefix(string(r.head), "VALKEY")
	r.add(r.hold[:1])
	sum := r.sum
	r.hold[0] = 0 // the answer is given once
	want := binary.LittleEndian.Uint64(r.hold[1:])
	return magic && (want == 0 || want == sum) // 0: checksums turned off
}
