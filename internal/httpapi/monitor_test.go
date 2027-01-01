package httpapi

import (
	"context"
	"strings"
	"testing"
)

func (f *fakeStore) Setting(_ context.Context, key string) ([]byte, error) {
	return f.settings[key], nil
}
func (f *fakeStore) SetSetting(_ context.Context, key string, v []byte) error {
	if f.settings == nil {
		f.settings = map[string][]byte{}
	}
	if f.settings[key] = v; v == nil {
		delete(f.settings, key)
	}
	return nil
}
func (f *fakeStore) SetMonitor(_ context.Context, id string, on bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	s := f.servers[id]
	s.Monitor = on
	f.servers[id] = s
	return nil
}

func TestMonitoringSettings(t *testing.T) {
	f := newTermFixture(t, false)
	f.call("PATCH", "/servers/srv/monitor", `{"enabled":true}`, 400)
	f.call("PATCH", "/servers/srv/monitor", `{"enabled":true,"confirm":true}`, 200)
	if !f.db.servers["srv"].Monitor || !f.audited("server.monitor.enable", "ok") {
		t.Fatal("not enabled or not audited")
	}
	f.call("GET", "/servers/srv/history?range=9y", "", 400)
	f.call("POST", "/checks", `{"url":"file:///etc/passwd"}`, 400)
	f.call("POST", "/notifications/test", `{}`, 409)
	f.call("PUT", "/notifications", `{"discord":"https://evil.test/api/webhooks/123456/`+strings.Repeat("a", 60)+`"}`, 400)
	secret := strings.Repeat("s", 60)
	raw := f.call("PUT", "/notifications", `{"lang":"es","discord":"https://discord.com/api/webhooks/123456/`+secret+`"}`, 200)
	raw = append(raw, f.call("GET", "/notifications", "", 200)...)
	if strings.Contains(string(raw)+string(f.db.settings["notify.discord"]), secret) || !strings.Contains(string(raw), "true") {
		t.Fatal("webhook exposed or lost", string(raw))
	}
	for _, a := range f.db.audits {
		if strings.Contains(a.Target+a.Result, secret) {
			t.Fatal("webhook audited")
		}
	}
	f.call("PUT", "/notifications", `{"discord":""}`, 200)
	if len(f.db.settings) != 0 {
		t.Fatal("not removed")
	}
}
