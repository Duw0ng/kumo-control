package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

func TestProtectedContainerNeedsItsName(t *testing.T) {
	vault, e := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	encrypted, e := vault.Seal("one", []byte("mock-key"))
	if e != nil {
		t.Fatal(e)
	}
	timeout, cid := 60, strings.Repeat("b", 64)
	running := model.ContainerState{Name: "shop-db", Image: "postgres:16", StopTimeout: &timeout, Status: "running", Running: true, StartedAt: "before"}
	db := &fakeStore{servers: map[string]model.Server{"one": {ID: "one", Control: true, EncryptedKey: encrypted}}}
	rem := &fakeRemote{states: map[string]model.ContainerState{"one" + cid: running}}
	origin := "http://localhost:8080"
	h := New(db, rem, vault, "a-long-test-password", origin, false)
	var cookie *http.Cookie
	req := func(method, path, body string, want int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, origin+"/api/v1"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		if cookie != nil {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != want {
			t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, want, w.Body.String())
		}
		return w
	}
	base := "/servers/one/containers/" + cid
	req("PATCH", base+"/protection", `{"protected":false,"confirm":true,"confirmName":"shop-db"}`, 401)
	cookie = req("POST", "/login", `{"password":"a-long-test-password"}`, 200).Result().Cookies()[0]

	stop := func(body string) model.Job {
		t.Helper()
		w := req("POST", base+"/action", body, 202)
		if strings.Contains(w.Body.String(), "confirmName") {
			t.Fatal("typed name returned")
		}
		var j model.Job
		if e := json.Unmarshal(w.Body.Bytes(), &j); e != nil {
			t.Fatal(e)
		}
		return waitJob(t, db, j.ID)
	}
	if j := stop(`{"action":"stop","confirm":true}`); j.Detail != "name_confirmation_required" || rem.actions.Load() != 0 {
		t.Fatalf("protected container stopped without its name: %+v", j)
	}
	var state model.ContainerState
	json.Unmarshal(req("GET", base+"/inspect", "", 200).Body.Bytes(), &state)
	if !state.Protected || state.Kind != model.KindDatabase {
		t.Fatalf("inspect: %+v", state)
	}
	req("PATCH", base+"/protection", `{"protected":false}`, 400)
	req("PATCH", base+"/protection", `{"protected":false,"confirm":true}`, 400)
	req("PATCH", base+"/protection", `{"protected":false,"confirm":true,"confirmName":"shop"}`, 400)
	if len(db.protections) != 0 {
		t.Fatal("protection removed without the name")
	}
	req("PATCH", base+"/protection", `{"protected":false,"confirm":true,"confirmName":"shop-db"}`, 200)
	req("PATCH", base+"/protection", `{"protected":true,"confirm":true}`, 200)
	if !db.protections["one"]["shop-db"] {
		t.Fatal("protection not restored")
	}
	if j := stop(`{"action":"stop","confirm":true,"confirmName":"shop-db"}`); j.Status != model.JobSucceeded || rem.actions.Load() != 1 {
		t.Fatalf("typed name rejected: %+v", j)
	}
	seen := 0
	for _, a := range db.audits {
		if (a.Action == "container.unprotect" || a.Action == "container.protect") && a.Result == "ok" {
			seen++
		}
	}
	if seen != 2 {
		t.Fatalf("audited %d protection changes", seen)
	}
}
