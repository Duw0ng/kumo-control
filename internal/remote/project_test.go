package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"testing"
)

func TestDependencies(t *testing.T) {
	got := dependencies("db:service_healthy:false, cache:service_started:true,old,")
	want := map[string]string{"db": "service_healthy", "cache": "service_started", "old": "service_started"}
	if !reflect.DeepEqual(got, want) || len(dependencies("")) != 0 {
		t.Fatal(got)
	}
}

func TestProjectNeverIncludesOtherProjects(t *testing.T) {
	a, b := strings.Repeat("a", 64), strings.Repeat("b", 64)
	d := testDocker(t, func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/containers/json") {
			var f map[string][]string
			if json.Unmarshal([]byte(r.URL.Query().Get("filters")), &f) != nil || f["label"][0] != `com.docker.compose.project=sh"op` {
				t.Error("filter:", r.URL.RawQuery)
			}
			// A host that ignores the filter must not widen the action.
			fmt.Fprintf(w, `[{"Id":%q,"Labels":{"com.docker.compose.project":"sh\"op","com.docker.compose.service":"web","com.docker.compose.depends_on":"db:service_healthy:false"}},{"Id":%q,"Labels":{"com.docker.compose.project":"other"}}]`, a, b)
			return
		}
		io.WriteString(w, `{"Name":"/shop-web","State":{"Status":"running","Running":true,"Health":{"Status":"healthy"}}}`)
	})
	got, e := d.project(context.Background(), `sh"op`)
	if e != nil || len(got) != 1 || got[0].ID != a || got[0].State.Health != "healthy" || got[0].DependsOn["db"] != "service_healthy" {
		t.Fatalf("%+v %v", got, e)
	}
	if _, e = d.project(context.Background(), ""); e == nil {
		t.Fatal("empty project would match every container")
	}
}

func TestInventoryAndVolumeSizes(t *testing.T) {
	anonymous := strings.Repeat("c", 64)
	d := testDocker(t, func(w http.ResponseWriter, r *http.Request) {
		switch strings.TrimPrefix(r.URL.Path, "/v1.52") {
		case "/containers/json":
			fmt.Fprintf(w, `[{"Id":%q,"ImageID":"sha256:1","Names":["/shop-db"],"Mounts":[{"Type":"volume","Name":"data"},{"Type":"volume","Name":"data"},{"Type":"bind","Name":""}],"NetworkSettings":{"Networks":{"shop":{"IPAddress":"x"}}}}]`, strings.Repeat("a", 64))
		case "/images/json":
			io.WriteString(w, `[{"Id":"sha256:2","RepoTags":["<none>:<none>"],"Size":5},{"Id":"sha256:1","RepoTags":["postgres:16"],"Size":9,"Created":1700000000}]`)
		case "/volumes":
			fmt.Fprintf(w, `{"Volumes":[{"Name":"data","Driver":"local","Labels":{"com.docker.compose.project":"shop","token":"SECRET"},"Mountpoint":"/x"},{"Name":%q,"Driver":"local"}]}`, anonymous)
		case "/networks":
			io.WriteString(w, `[{"Name":"shop","Id":"n1","Driver":"bridge"},{"Name":"bridge","Id":"n2","Driver":"bridge"}]`)
		case "/v1.44/system/df":
			fmt.Fprintf(w, `{"Volumes":[{"Name":"data","UsageData":{"Size":123}},{"Name":%q,"UsageData":{"Size":-1}}]}`, anonymous)
		default:
			t.Error("unexpected", r.URL.Path)
		}
	})
	d.api = "/v1.52"
	got, e := d.inventory(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	raw, _ := json.Marshal(got)
	if strings.Contains(string(raw), "SECRET") || strings.Contains(string(raw), "null") {
		t.Fatal(string(raw))
	}
	if got.Images[0].Tags[0] != "postgres:16" || got.Images[0].UsedBy[0] != "shop-db" || len(got.Images[1].Tags)+len(got.Images[1].UsedBy) != 0 {
		t.Fatalf("%+v", got.Images)
	}
	if v := got.Volumes; !v[0].Anonymous || len(v[0].UsedBy) != 0 || v[1].Project != "shop" || len(v[1].UsedBy) != 1 {
		t.Fatalf("%+v", v)
	}
	if n := got.Networks; !n[0].BuiltIn || n[1].BuiltIn || n[1].UsedBy[0] != "shop-db" {
		t.Fatalf("%+v", n)
	}
	sizes, e := d.volumeSizes(context.Background())
	if e != nil || len(sizes) != 1 || sizes["data"] != 123 {
		t.Fatal(sizes, e)
	}
}
