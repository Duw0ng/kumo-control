package httpapi

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
)

func (f *termFixture) call(method, path, body string, want int) []byte {
	f.t.Helper()
	r, _ := http.NewRequest(method, f.url+path, strings.NewReader(body))
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Content-Type", "application/json")
	r.AddCookie(f.cookie)
	res, e := http.DefaultClient.Do(r)
	if e != nil {
		f.t.Fatal(e)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		f.t.Fatalf("%s %s: %d want %d: %s", method, path, res.StatusCode, want, raw)
	}
	return raw
}

func projectFixture(t *testing.T) (*termFixture, string, string) {
	f := newTermFixture(t, false)
	app, db := strings.Repeat("a", 64), strings.Repeat("d", 64)
	timeout := 60
	f.db.servers["srv"] = model.Server{ID: "srv", Control: true, EncryptedKey: f.db.servers["srv"].EncryptedKey}
	appState := model.ContainerState{Name: "shop-app", Image: "shop", Status: "running", Running: true, StartedAt: "x"}
	dbState := model.ContainerState{Name: "shop-db", Image: "postgres:16", StopTimeout: &timeout, Status: "running", Running: true, StartedAt: "x"}
	f.remote.states = map[string]model.ContainerState{"srv" + app: appState, "srv" + db: dbState}
	f.remote.project = []model.ProjectContainer{
		{ID: db, Service: "db", State: dbState},
		{ID: app, Service: "app", State: appState, DependsOn: map[string]string{"db": "service_started"}},
	}
	return f, app, db
}

func TestProjectAction(t *testing.T) {
	f, app, db := projectFixture(t)
	path := "/servers/srv/projects/shop"
	var plan model.ProjectPlan
	json.Unmarshal(f.call("GET", path+"/plan?action=stop", "", 200), &plan)
	if len(plan.Steps) != 2 || plan.Steps[0].ID != app || !plan.Steps[1].Protected || plan.Steps[0].StopTimeout != nil {
		t.Fatalf("%+v", plan)
	}
	f.call("GET", path+"/plan?action=kill", "", 400)
	both := `"containers":["` + db + `","` + app + `"]`
	for body, want := range map[string]int{
		`{"action":"stop",` + both + `}`:                                                               400, // not confirmed
		`{"action":"stop","confirm":true,"containers":[]}`:                                             400,
		`{"action":"unpause","confirm":true,` + both + `}`:                                             400,
		`{"action":"stop","confirm":true,"defaultTimeoutAcknowledged":true,` + both + `}`:              400, // protected
		`{"action":"stop","confirm":true,"confirmName":"shop",` + both + `}`:                           400, // default timeout
		`{"action":"stop","confirm":true,"confirmName":"shop","containers":["` + app + `","unknown"]}`: 409,
		`{"action":"start","confirm":true,"confirmName":"shop",` + both + `}`:                          409, // nothing to start
	} {
		f.call("POST", path+"/action", body, want)
	}
	if f.remote.actions.Load() != 0 {
		t.Fatal("an invalid request reached Docker")
	}
	raw := f.call("POST", path+"/action", `{"action":"stop","confirm":true,"confirmName":"shop","defaultTimeoutAcknowledged":true,`+both+`}`, 202)
	var records []model.Job
	json.Unmarshal(raw, &records)
	if len(records) != 2 || records[0].ContainerID != app || records[1].Step != 2 || records[0].Batch == "" {
		t.Fatalf("the plan decides the order, not the request: %s", raw)
	}
	for _, j := range records {
		if done := waitJob(t, f.db, j.ID); done.Status != model.JobSucceeded {
			t.Fatalf("%+v", done)
		}
	}
	if !f.audited("project.stop", "requested") || !f.audited("project.stop", "ok") {
		t.Fatal("project action not audited")
	}
}

func TestProjectActionBlocksServerAndCanBeCancelled(t *testing.T) {
	f, app, db := projectFixture(t)
	f.remote.started, f.remote.unblock = make(chan string, 2), make(chan struct{})
	var records []model.Job
	json.Unmarshal(f.call("POST", "/servers/srv/projects/shop/action", `{"action":"stop","confirm":true,"confirmName":"shop","defaultTimeoutAcknowledged":true,"containers":["`+app+`","`+db+`"]}`, 202), &records)
	<-f.remote.started
	f.call("POST", "/servers/srv/containers/"+db+"/action", `{"action":"stop","confirm":true}`, 409)
	f.call("DELETE", "/servers/srv", `{"confirm":true}`, 409)
	f.call("POST", "/batches/"+records[0].Batch+"/cancel", `{}`, 400)
	f.call("POST", "/batches/"+records[0].Batch+"/cancel", `{"confirm":true}`, 200)
	f.call("POST", "/batches/"+records[0].Batch+"/cancel", `{"confirm":true}`, 409)
	close(f.remote.unblock)
	if j := waitJob(t, f.db, records[0].ID); j.Status != model.JobSucceeded {
		t.Fatalf("the step in progress must finish: %+v", j)
	}
	if j := waitJob(t, f.db, records[1].ID); j.Detail != "batch_cancelled" {
		t.Fatalf("%+v", j)
	}
	if !f.audited("project.stop", "cancelled") || f.remote.actions.Load() != 1 {
		t.Fatal("cancelled step was sent", f.remote.actions.Load())
	}
}

func TestProjectNeedsControl(t *testing.T) {
	f, app, _ := projectFixture(t)
	s := f.db.servers["srv"]
	s.Control = false
	f.db.servers["srv"] = s
	f.call("POST", "/servers/srv/projects/shop/action", `{"action":"stop","confirm":true,"defaultTimeoutAcknowledged":true,"containers":["`+app+`"]}`, 403)
	f.remote.project = nil
	f.call("GET", "/servers/srv/projects/shop/plan?action=stop", "", 404)
}

func TestVolumeSizesStreamEnds(t *testing.T) {
	f := newTermFixture(t, false)
	c, _ := f.connect(testOrigin, "/servers/srv/volume-sizes/stream", "", f.cookie)
	if _, m := f.read(c); !strings.Contains(m, `"sizes":{"data":5}`) {
		t.Fatal(m)
	}
	if _, m := f.read(c); !strings.Contains(m, `"done"`) {
		t.Fatal(m)
	}
	time.Sleep(20 * time.Millisecond)
	f.call("GET", "/servers/srv/inventory", "", 200)
}
