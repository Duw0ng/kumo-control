package remote

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func TestChangeResource(t *testing.T) {
	id := func(c string) string { return strings.Repeat(c, 64) }
	calls := []string{}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodGet {
			calls = append(calls, r.Method+" "+r.URL.Path+" "+string(body))
			io.WriteString(w, "{}")
			return
		}
		switch r.URL.Path {
		case "/containers/json":
			io.WriteString(w, `[{"ID":"`+id("c")+`","ImageID":"sha256:`+id("a")+`","Names":["/web"],"Mounts":[{"Type":"volume","Name":"datos"}],"NetworkSettings":{"Networks":{"red":{}}}}]`)
		case "/images/json":
			io.WriteString(w, `[{"Id":"sha256:`+id("a")+`","RepoTags":["app:1"]},{"Id":"sha256:`+id("b")+`","RepoTags":["old:1","reg.io/x/old:2"]},{"Id":"sha256:`+id("d")+`"}]`)
		case "/volumes":
			io.WriteString(w, `{"Volumes":[{"Name":"datos"},{"Name":"viejo"}]}`)
		case "/networks":
			io.WriteString(w, `[{"Id":"`+id("1")+`","Name":"bridge"},{"Id":"`+id("2")+`","Name":"red"},{"Id":"`+id("3")+`","Name":"sola"}]`)
		case "/containers/" + id("c") + "/json":
			io.WriteString(w, `{"Name":"/web","State":{"Status":"running","Running":true},"Config":{}}`)
		case "/containers/" + id("e") + "/json":
			io.WriteString(w, `{"Name":"/parado","State":{"Status":"exited"},"Config":{}}`)
		case "/volumes/datos":
			io.WriteString(w, `{}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer s.Close()
	d := &dockerClient{http: &http.Client{Transport: rewriteTransport{strings.TrimPrefix(s.URL, "http://")}}}
	for _, c := range []struct {
		change  model.ResourceChange
		confirm string
		err     error
		sent    string
	}{
		{model.ResourceChange{Kind: "image", Action: "remove", ID: "sha256:" + id("a")}, "", ErrInUse, ""},
		{model.ResourceChange{Kind: "image", Action: "remove", ID: "sha256:" + id("b")}, "", nil, "DELETE /images/old:1 |DELETE /images/reg.io/x/old:2 "},
		{model.ResourceChange{Kind: "image", Action: "remove", ID: "sha256:" + id("d")}, "", nil, "DELETE /images/sha256:" + id("d") + " "},
		{model.ResourceChange{Kind: "image", Action: "remove", ID: "sha256:" + id("f")}, "", ErrResource, ""},
		{model.ResourceChange{Kind: "volume", Action: "remove", ID: "datos"}, "datos", ErrInUse, ""},
		{model.ResourceChange{Kind: "volume", Action: "remove", ID: "viejo"}, "viej", ErrNameMismatch, ""},
		{model.ResourceChange{Kind: "volume", Action: "remove", ID: "viejo"}, "viejo", nil, "DELETE /volumes/viejo "},
		{model.ResourceChange{Kind: "volume", Action: "create", Name: "nuevo"}, "", nil, `POST /volumes/create {"Name":"nuevo"}`},
		{model.ResourceChange{Kind: "network", Action: "remove", ID: id("1")}, "", ErrBuiltIn, ""},
		{model.ResourceChange{Kind: "network", Action: "remove", ID: id("2")}, "", ErrInUse, ""},
		{model.ResourceChange{Kind: "network", Action: "remove", ID: id("3")}, "", nil, "DELETE /networks/" + id("3") + " "},
		{model.ResourceChange{Kind: "network", Action: "connect", ID: id("3"), Container: "web"}, "", nil, "POST /networks/" + id("3") + `/connect {"Container":"web"}`},
		{model.ResourceChange{Kind: "network", Action: "disconnect", ID: id("2"), Container: "web"}, "", ErrNameMismatch, ""},
		{model.ResourceChange{Kind: "network", Action: "disconnect", ID: id("2"), Container: "web"}, "web", nil, "POST /networks/" + id("2") + `/disconnect {"Container":"web"}`},
		{model.ResourceChange{Kind: "container", Action: "remove", ID: id("c")}, "web", ErrRunning, ""},
		{model.ResourceChange{Kind: "container", Action: "remove", ID: id("e")}, "", ErrNameMismatch, ""},
		{model.ResourceChange{Kind: "container", Action: "remove", ID: id("e")}, "parado", nil, "DELETE /containers/" + id("e") + " "},
	} {
		calls = nil
		if !c.change.Valid() {
			t.Fatal("not valid", c.change)
		}
		if _, e := d.change(context.Background(), c.change, c.confirm); !errors.Is(e, c.err) || strings.Join(calls, "|") != c.sent {
			t.Errorf("%+v: %v %q", c.change, e, calls)
		}
	}
	var taken *DockerError
	if _, e := d.change(context.Background(), model.ResourceChange{Kind: "volume", Action: "create", Name: "datos"}, ""); !errors.As(e, &taken) || taken.Status != 409 {
		t.Error(e)
	}
	for _, bad := range []model.ResourceChange{{Kind: "volume", Action: "remove", ID: "../x"}, {Kind: "image", Action: "remove", ID: "app:1"}, {Kind: "volume", Action: "connect", ID: "x"}, {Kind: "container", Action: "create", Name: "x"}, {Kind: "network", Action: "connect", ID: id("1"), Container: "a/b"}} {
		if bad.Valid() {
			t.Error("accepted", bad)
		}
	}
}
