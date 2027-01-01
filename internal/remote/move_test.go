package remote

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func moving(t *testing.T, config string) *mover {
	t.Helper()
	m := &mover{project: "shop", source: model.ComposeSource{Dir: "/home/u/shop"}, ids: [4]int{1001, 1001, 1000, 1002}}
	if e := json.Unmarshal([]byte(config), &m.config); e != nil {
		t.Fatal(e)
	}
	return m
}

// The user of each server has its own number; the data of containers does not
// depend on it.
func TestMoveOwners(t *testing.T) {
	m := moving(t, `{"services":{"web":{"volumes":[{"type":"bind","source":"/home/u/shop/data","target":"/d"},{"type":"bind","source":"/home/u/shop/conf","target":"/c","read_only":true}]}}}`)
	pack := &bytes.Buffer{}
	z := gzip.NewWriter(pack)
	w := tar.NewWriter(z)
	for _, h := range []tar.Header{
		{Name: "kumo-data/", Typeflag: tar.TypeDir, Uid: 0, Gid: 0, Mode: 0o755},
		{Name: "kumo-data/compose.yaml", Uid: 1001, Gid: 1001, Size: 2, Mode: 0o640, Uname: "u"},
		{Name: "kumo-data/root", Uid: 0, Gid: 0, Mode: 0o600},
		{Name: "kumo-data/data/x", Uid: 1001, Gid: 1001, Mode: 0o600},
		{Name: "kumo-data/database", Uid: 1001, Gid: 5, Mode: 0o600},
		{Name: "kumo-data/conf/y", Uid: 1001, Gid: 1001, Mode: 0o600},
		{Name: "kumo-data/link", Typeflag: tar.TypeSymlink, Linkname: "data/x", Uid: 1001, Gid: 1001},
	} {
		if e := w.WriteHeader(&h); e != nil {
			t.Fatal(e)
		}
		w.Write(bytes.Repeat([]byte("a"), int(h.Size)))
	}
	w.Close()
	z.Close()
	out := &bytes.Buffer{}
	if e := m.owners(bytes.NewReader(pack.Bytes()), out); e != nil {
		t.Fatal(e)
	}
	g, _ := gzip.NewReader(out)
	r := tar.NewReader(g)
	got := map[string][2]int{}
	for {
		h, e := r.Next()
		if e == io.EOF {
			break
		}
		if e != nil {
			t.Fatal(e)
		}
		got[h.Name] = [2]int{h.Uid, h.Gid}
	}
	for name, want := range map[string][2]int{"kumo-data/": {1000, 1002}, "kumo-data/compose.yaml": {1000, 1002}, "kumo-data/root": {0, 0}, "kumo-data/data/x": {1001, 1001}, "kumo-data/database": {1000, 5}, "kumo-data/conf/y": {1000, 1002}, "kumo-data/link": {1000, 1002}} {
		if got[name] != want {
			t.Error(name, got[name], want)
		}
	}
	// A copy cut short is never taken for a whole one.
	if e := m.owners(bytes.NewReader(pack.Bytes()[:pack.Len()-20]), io.Discard); e == nil {
		t.Error("accepted half a copy")
	}
}

func TestMoveProblems(t *testing.T) {
	m := moving(t, `{"services":{
"a":{"container_name":"db","network_mode":"container:x","volumes":[{"type":"bind","source":"/srv/data"},{"type":"bind","source":"/var/run/docker.sock"},{"type":"bind","source":"/proc","read_only":true},{"type":"bind","source":"/home/u/shop/x"},{"type":"bind","source":"/home/u/shopping"}],
"ports":[{"target":80,"published":"8080","protocol":"tcp"},{"target":53,"published":"53","protocol":"udp"},{"target":9}]},
"b":{}},
"volumes":{"v":{"name":"shop_v"},"w":{"name":"shop_w"},"n":{"name":"nfs","driver_opts":{"type":"nfs"}}},
"networks":{"default":{"name":"shop_default"},"p":{"name":"proxy","external":true},"q":{"name":"here","external":true}},
"secrets":{"s":{"file":"/etc/secret"}}}`)
	var problems, notes []string
	add := func(list *[]string) func(string, string) {
		return func(code, detail string) { *list = append(*list, code+" "+detail) }
	}
	m.services(map[string]string{"busy": "tcp/22\ntcp/8080\ntcp/53\n", "names": "db\n", "volumes": "shop_w\nother\n", "networks": "bridge\nhere\n"}, "/home/u/shop", add(&problems), add(&notes))
	slices.Sort(problems)
	want := []string{"bind a: /home/u/shopping", "bind a: /srv/data", "bind s: /etc/secret", "container a: container:x", "container_name db", "port 8080/tcp", "volume shop_w", "volume_driver nfs"}
	if !slices.Equal(problems, want) || !slices.Equal(notes, []string{"network proxy"}) {
		t.Errorf("%q\n%q", problems, notes)
	}
	if !slices.Equal(m.plan.Ports, []string{"53/udp", "8080/tcp"}) {
		t.Error(m.plan.Ports)
	}
}

// A pipe would hide that the first command failed.
func TestZippedTellsFailures(t *testing.T) {
	if out, e := exec.Command("sh", "-c", zipped("printf hello")).Output(); e != nil || len(out) == 0 {
		t.Error(e)
	}
	if e := exec.Command("sh", "-c", zipped("printf half; false")).Run(); e == nil {
		t.Error("a failure passed for a whole copy")
	}
	if !strings.Contains(moveThere, "PROJECT") {
		t.Error("the name is not put in the script")
	}
}
