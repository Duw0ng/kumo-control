package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDetailsAreReadOnlyAndNeverExposeSecrets(t *testing.T) {
	id := strings.Repeat("a", 64)
	anonymous := strings.Repeat("b", 64)
	labels := `"com.docker.compose.project":"games","com.docker.compose.service":"crafty","com.docker.compose.project.config_files":"/srv/a.yml,/srv/b.yml","com.docker.compose.project.working_dir":"/srv","api.token":"SECRET"`
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("mutation sent: %s", r.Method)
		}
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			fmt.Fprintf(w, `[{"Id":%q,"Names":["/crafty"],"State":"running","Labels":{%s}}]`, id, labels)
			return
		}
		fmt.Fprintf(w, `{"Name":"/crafty","Created":"2026-01-01T00:00:00Z","Args":["--password=SECRET"],
"Config":{"Image":"crafty:4","Env":["TOKEN=SECRET"],"Cmd":["SECRET"],"StopTimeout":null,"Labels":{%s}},
"State":{"Status":"running","Health":{"Status":"healthy","Log":[{"Output":"SECRET"}]}},
"HostConfig":{"Privileged":true,"RestartPolicy":{"Name":""}},
"Mounts":[{"Type":"volume","Name":%q,"Source":"/v","Destination":"/z","RW":true},
{"Type":"bind","Source":"/var/run/docker.sock","Destination":"/var/run/docker.sock","RW":false}],
"NetworkSettings":{"Networks":{"web":{"IPAddress":"172.18.0.2"},"db":null}}}`, labels, anonymous)
	}))
	defer s.Close()
	d := &dockerClient{api: "/v1.47", http: &http.Client{Transport: rewriteTransport{strings.TrimPrefix(s.URL, "http://")}}}
	got, e := d.details(context.Background(), id)
	if e != nil {
		t.Fatal(e)
	}
	list, e := d.containers(context.Background())
	if e != nil || len(list) != 1 || list[0].Project != "games" || list[0].Service != "crafty" {
		t.Fatal(list, e)
	}
	raw, _ := json.Marshal([]any{got, list})
	if strings.Contains(string(raw), "SECRET") {
		t.Fatalf("secret leaked: %s", raw)
	}
	if got.RestartPolicy != "no" || got.StopTimeout != nil || !got.Privileged || !got.DockerSocket || got.Health != "healthy" || got.Service != "crafty" || len(got.ComposeFiles) != 2 || got.ComposeDirectory != "/srv" {
		t.Fatalf("%+v", got)
	}
	if len(got.Mounts) != 2 || !got.Mounts[0].ReadOnly || !got.Mounts[1].Anonymous || len(got.Networks) != 2 || got.Networks[1].IP != "172.18.0.2" {
		t.Fatalf("%+v %+v", got.Mounts, got.Networks)
	}
	if _, e = d.details(context.Background(), "../x"); e == nil {
		t.Fatal("invalid ID accepted")
	}
}
