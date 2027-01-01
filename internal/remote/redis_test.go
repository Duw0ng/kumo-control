package remote

import (
	"os"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestRedisPassword(t *testing.T) {
	for described, want := range map[string]string{
		`{"Cmd":["redis-server"],"Env":["A=b"]}`:                                                                           "",
		`{"Entrypoint":["docker-entrypoint.sh"],"Cmd":["redis-server","--requirepass","con espacio $1"]}`:                  "con espacio $1",
		`{"Cmd":["sh","-c","exec redis-server --save 60 1 --requirepass \"$REDIS_PASS\""],"Env":["X=1","REDIS_PASS=a=b"]}`: "a=b",
		`{"Cmd":["sh","-c","redis-server --requirepass ${P}"],"Env":["P=uno\ndos"]}`:                                       "",
		`{"Cmd":["valkey-server --requirepass=abc"]}`:                                                                      "abc",
		`{"Cmd":["sh","-c","redis-server --requirepass $NADA"]}`:                                                           "",
		`no`: "",
	} {
		if got := redisPassword(described); got != want {
			t.Errorf("%s: %q", described, got)
		}
	}
}

func TestRDB(t *testing.T) {
	file, e := os.ReadFile("testdata/redis7.rdb") // made by a real Redis 7.0
	if e != nil {
		t.Fatal(e)
	}
	check := func(p []byte, step int) bool {
		r := &RDB{}
		for len(p) > 0 {
			n := min(step, len(p))
			r.Write(p[:n])
			p = p[n:]
		}
		return r.Complete()
	}
	for _, step := range []int{1, 3, 9, 50, 1000} {
		if !check(file, step) {
			t.Error("a good file was refused in pieces of", step)
		}
	}
	bad := append([]byte{}, file...)
	bad[len(bad)/2] ^= 1
	if check(bad, 7) || check(file[:len(file)-1], 7) || check(nil, 1) || check(append(file, 0), 5) {
		t.Error("a damaged file was accepted")
	}
	if !DumpComplete(model.EngineRedis, file) || DumpComplete(model.EngineRedis, file[:20]) || DumpComplete(model.EngineRedis, nil) {
		t.Error("end mark")
	}
}
