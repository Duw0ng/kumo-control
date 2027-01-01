package remote

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type rewriteTransport struct{ base string }

func (r rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	clone := req.Clone(req.Context())
	clone.URL.Scheme = "http"
	clone.URL.Host = r.base
	return http.DefaultTransport.RoundTrip(clone)
}
func TestDockerHTTPContract(t *testing.T) {
	id := strings.Repeat("a", 64)
	var calls atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1.47/containers/json":
			if r.URL.Query().Get("all") != "1" {
				t.Error("missing all=1")
			}
			fmt.Fprintf(w, `[{"Id":"%s","Names":["/sample"],"Image":"alpine","State":"running","Status":"Up","Ports":[]}]`, id)
		case "/v1.47/containers/" + id + "/restart", "/v1.47/containers/" + id + "/stop", "/v1.47/containers/" + id + "/unpause":
			if r.Method != "POST" || r.URL.RawQuery != "" {
				t.Error("wrong mutation")
			}
			calls.Add(1)
			w.WriteHeader(204)
		case "/v1.47/containers/" + id + "/json":
			fmt.Fprint(w, `{"Config":{"Tty":false},"State":{"Status":"running","Running":true,"StartedAt":"2026-12-30T00:00:00Z"}}`)
		case "/v1.47/containers/" + id + "/logs":
			if r.URL.Query().Get("tail") != "200" {
				t.Error("logs not bounded")
			}
			w.Write(append([]byte{1, 0, 0, 0, 0, 0, 0, 3}, []byte("hey")...))
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	d := &dockerClient{api: "/v1.47", http: &http.Client{Transport: rewriteTransport{strings.TrimPrefix(s.URL, "http://")}}}
	ctx := context.Background()
	list, e := d.containers(ctx)
	if e != nil || len(list) != 1 || list[0].Name != "sample" {
		t.Fatal(list, e)
	}
	if e = d.action(ctx, id, "restart"); e != nil || calls.Load() != 1 {
		t.Fatal(e)
	}
	if e = d.action(ctx, id, "stop"); e != nil || calls.Load() != 2 {
		t.Fatal(e)
	}
	if e = d.action(ctx, id, "unpause"); e != nil || calls.Load() != 3 {
		t.Fatal(e)
	}
	if e = d.action(ctx, id, "remove"); e == nil || calls.Load() != 3 {
		t.Fatal("unexpected mutation")
	}
	state, e := d.inspect(ctx, id)
	if e != nil || !state.Running || state.Status != "running" {
		t.Fatal(state, e)
	}
	logs, e := d.logs(ctx, id)
	if e != nil || logs != "hey" {
		t.Fatal(logs, e)
	}
}

func TestDockerInspectTimeoutAndReason(t *testing.T) {
	id := strings.Repeat("b", 64)
	var configured atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/json") {
			config := "{}"
			switch configured.Load() {
			case 1:
				config = `{"StopTimeout":0}`
			case 2:
				config = `{"StopTimeout":60}`
			case 3:
				config = `{"StopTimeout":-1}`
			}
			fmt.Fprintf(w, `{"Name":"/fixture","Config":%s,"State":{"Status":"running","Running":true}}`, config)
			return
		}
		w.WriteHeader(409)
		fmt.Fprint(w, `{"message":"container is paused"}`)
	}))
	defer s.Close()
	d := &dockerClient{api: "/v1.47", http: &http.Client{Transport: rewriteTransport{strings.TrimPrefix(s.URL, "http://")}}}
	ctx := context.Background()
	st, e := d.inspect(ctx, id)
	if e != nil || st.StopTimeout != nil || st.Name != "fixture" {
		t.Fatal(st, e)
	}
	for i, want := range []int{0, 60, -1} {
		configured.Store(int32(i + 1))
		st, e = d.inspect(ctx, id)
		if e != nil || st.StopTimeout == nil || *st.StopTimeout != want {
			t.Fatal(st, e)
		}
	}
	e = d.action(ctx, id, "stop")
	code, detail := ErrorInfo(e)
	if code != "docker_conflict" || !strings.Contains(detail, "container is paused") {
		t.Fatal(code, detail)
	}
}
