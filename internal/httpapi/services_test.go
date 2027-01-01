package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/remote"
)

func (f *fakeRemote) Service(_ context.Context, _ model.Server, _ []byte, name string) (model.ServiceDetail, error) {
	if name == "nada" {
		return model.ServiceDetail{}, remote.ErrServiceMissing
	}
	return model.ServiceDetail{Name: name, Done: true}, nil
}
func (f *fakeRemote) ChangeService(_ context.Context, _ model.Server, _ []byte, name, _ string) (model.ServiceDetail, error) {
	return model.ServiceDetail{Name: name, Done: name != "roto"}, nil
}

func TestServiceRules(t *testing.T) {
	const url = "/servers/srv/services/"
	f := newTermFixture(t, true)
	stop := `{"action":"stop","confirm":true}`
	f.call("GET", url+"nginx", "", 200)
	f.call("GET", url+"nada", "", 404)
	f.call("POST", url+"nginx", stop, 403)
	s := f.db.servers["srv"]
	s.Control = true
	f.db.servers["srv"] = s
	f.call("POST", url+"nginx", `{"action":"stop"}`, 400)
	f.call("POST", url+"ssh", stop, 409)
	f.call("POST", url+"docker", stop, 409)
	f.call("POST", url+"nginx", `{"action":"mask","confirm":true}`, 400)
	f.call("POST", url+"nginx", stop, 200)
	f.call("POST", url+"roto", stop, 200)
	f.call("POST", url+"docker", `{"action":"restart","confirm":true}`, 200)
}

func (f *fakeRemote) DatabaseStatus(_ context.Context, _ model.Server, _ []byte, _, engine string) (model.DatabaseStatus, error) {
	return model.DatabaseStatus{Engine: engine, Version: "1"}, nil
}
func (f *fakeRemote) SetVariables(_ context.Context, _ model.Server, _ []byte, _ model.ComposeTarget, _ map[string]string, _ []string) error {
	return nil
}

func TestVariableRules(t *testing.T) {
	const url = "/servers/srv/projects/tienda/variables"
	f := newTermFixture(t, true)
	f.call("PUT", url, `{"values":{"A":"secreto"},"confirm":true}`, 200)
	f.call("PUT", url, `{"values":{"A":"secreto"}}`, 400)
	f.call("PUT", url, `{"values":{"A B":"x"},"confirm":true}`, 400)
	f.call("PUT", url, `{"confirm":true}`, 400)
	f.call("PUT", url, `{"profiles":[],"confirm":true}`, 200)
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Action, "secreto") {
			t.Fatal("a value reached the audit")
		}
	}
	s := f.db.servers["srv"]
	s.Terminal = false
	f.db.servers["srv"] = s
	f.call("PUT", url, `{"values":{"A":"x"},"confirm":true}`, 403)
	f.call("GET", "/servers/srv/containers/"+strings.Repeat("a", 64)+"/database", "", 403)
	f.call("GET", "/servers/srv/containers/nada/database", "", 400)
}
