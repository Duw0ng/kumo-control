package dns

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const zoneID = "00000000000000000000000000000001"
const recordID = "00000000000000000000000000000002"

func fake(t *testing.T, sent *map[string]any) Cloudflare {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer good" {
			w.WriteHeader(403)
			io.WriteString(w, `{"success":false,"errors":[{"code":9109,"message":"Invalid access token"}]}`)
			return
		}
		switch {
		case r.URL.Path == "/zones" && r.URL.Query().Get("page") == "1":
			io.WriteString(w, `{"success":true,"result":[{"id":"x","name":"other.org","status":"active"}],"result_info":{"total_pages":2}}`)
		case r.URL.Path == "/zones":
			io.WriteString(w, `{"success":true,"result":[{"id":"`+zoneID+`","name":"example.com","status":"active"}],"result_info":{"total_pages":2}}`)
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/dns_records"):
			io.WriteString(w, `{"success":true,"result":[{"id":"1","type":"SRV","name":"_g._tcp.example.com","content":"5 10 25565 mc.example.com","ttl":1,"data":{"priority":0,"weight":5,"port":25565,"target":"mc.example.com"}},
 {"id":"2","type":"TLSA","name":"a.example.com","content":"x","ttl":1},{"id":"3","type":"A","name":"b.example.com","content":"192.0.2.1","ttl":1,"proxiable":true,"proxied":true,"meta":{"read_only":true}}],"result_info":{"total_pages":1}}`)
		case r.Method == "GET":
			io.WriteString(w, `{"success":true,"result":{"id":"`+recordID+`","type":"A","name":"app.example.com","content":"192.0.2.1","ttl":1}}`)
		case r.Method == "DELETE":
			io.WriteString(w, `{"success":true,"result":{"id":"`+recordID+`"}}`)
		default:
			*sent = map[string]any{}
			json.NewDecoder(r.Body).Decode(sent)
			if (*sent)["name"] == "dup.example.com" {
				w.WriteHeader(400)
				io.WriteString(w, `{"success":false,"errors":[{"code":81058,"message":"An identical record already exists."}]}`)
				return
			}
			(*sent)["id"] = recordID
			b, _ := json.Marshal(map[string]any{"success": true, "result": sent})
			w.Write(b)
		}
	}))
	t.Cleanup(s.Close)
	return Cloudflare{Base: s.URL, Token: "good"}
}

func TestCloudflare(t *testing.T) {
	var sent map[string]any
	c, ctx := fake(t, &sent), context.Background()
	if z, e := c.Zones(ctx); e != nil || len(z) != 2 {
		t.Fatal(z, e)
	}
	if _, e := (Cloudflare{Base: c.Base, Token: "bad"}).Zones(ctx); !errors.Is(e, ErrToken) {
		t.Fatal(e)
	}
	list, e := c.Records(ctx, zoneID)
	if e != nil || len(list) != 3 || list[0].Content != "5 25565 mc.example.com" || !list[0].Editable || list[1].Editable || list[2].Editable {
		t.Fatalf("%+v %v", list, e)
	}
	r, e := c.Create(ctx, zoneID, Record{Type: "a", Name: "App", Content: "192.0.2.1", TTL: 1})
	if e != nil || r.Name != "app.example.com" || sent["proxied"] != false {
		t.Fatal(r, e, sent)
	}
	if _, e = c.Create(ctx, zoneID, Record{Type: "A", Name: "dup", Content: "192.0.2.1", TTL: 1}); !errors.Is(e, ErrRejected) || !strings.Contains(e.Error(), "identical") {
		t.Fatal(e)
	}
	if _, e = c.Create(ctx, "00000000000000000000000000000009", Record{Type: "A", Name: "x", Content: "192.0.2.1", TTL: 1}); !errors.Is(e, ErrMissing) {
		t.Fatal(e)
	}
	// Somebody else changed it: nothing is written.
	if _, e = c.Update(ctx, zoneID, recordID, "old", Record{Type: "A", Name: "app", Content: "192.0.2.9", TTL: 1}); !errors.Is(e, ErrChanged) {
		t.Fatal(e)
	}
	now, _ := c.current(ctx, zoneID, recordID, "")
	if r, e = c.Update(ctx, zoneID, recordID, now.Revision, Record{Type: "A", Name: "app", Content: "192.0.2.9", TTL: 120}); e != nil || r.Content != "192.0.2.9" || r.TTL != 120 {
		t.Fatal(r, e)
	}
	if _, e = c.Update(ctx, zoneID, recordID, now.Revision, Record{Type: "TXT", Name: "app", Content: "x", TTL: 1}); !errors.Is(e, ErrRecord) {
		t.Fatal(e)
	}
	if _, e = c.Delete(ctx, zoneID, "../../user", now.Revision); !errors.Is(e, ErrMissing) {
		t.Fatal(e)
	}
	if r, e = c.Delete(ctx, zoneID, recordID, now.Revision); e != nil || r.Name != "app.example.com" {
		t.Fatal(r, e)
	}
}

func TestRecordForms(t *testing.T) {
	for in, want := range map[Record]string{
		{Type: "A", Name: "@", Content: "192.0.2.1", TTL: 1}:                              "example.com",
		{Type: "AAAA", Name: "*.dev", Content: "2001:db8::1", TTL: 60}:                    "*.dev.example.com",
		{Type: "CNAME", Name: "www.example.com", Content: "example.com", TTL: 1}:          "www.example.com",
		{Type: "MX", Name: "", Content: "mail.example.net", TTL: 1, Priority: 10}:         "example.com",
		{Type: "TXT", Name: "_dmarc", Content: "v=DMARC1; p=none", TTL: 1}:                "_dmarc.example.com",
		{Type: "CAA", Name: "@", Content: `0 issue "letsencrypt.org"`, TTL: 1}:            "example.com",
		{Type: "SRV", Name: "_minecraft._tcp", Content: "5 25565 mc.example.com", TTL: 1}: "_minecraft._tcp.example.com",
		{Type: "A", Name: "a", Content: "2001:db8::1", TTL: 1}:                            "",
		{Type: "A", Name: "a b", Content: "192.0.2.1", TTL: 1}:                            "",
		{Type: "A", Name: "a", Content: "192.0.2.1", TTL: 5}:                              "",
		{Type: "CNAME", Name: "www", Content: "www.example.com", TTL: 1}:                  "",
		{Type: "CNAME", Name: "www", Content: "https://example.com/", TTL: 1}:             "",
		{Type: "TLSA", Name: "www", Content: "x", TTL: 1}:                                 "",
		{Type: "SRV", Name: "_a._tcp", Content: "5 99999 mc.example.com", TTL: 1}:         "",
		{Type: "TXT", Name: "a", Content: "line\nbreak", TTL: 1}:                          "",
	} {
		out, e := in.body("example.com")
		if want == "" && e == nil || want != "" && (e != nil || out["name"] != want) {
			t.Errorf("%+v: %v %v", in, out, e)
		}
	}
	r := Record{Type: "TXT", Name: "a", Content: strings.Repeat(`ñ"`, 300), TTL: 1}
	if _, e := r.body("example.com"); e != nil {
		t.Fatal(e)
	}
	joined := ""
	for _, part := range strings.Split(r.Content, `" "`) {
		if part = strings.Trim(part, `"`); len(part) > 255 || !strings.HasPrefix(r.Content, `"`) {
			t.Fatal(len(part))
		}
		joined += part
	}
	if strings.Count(r.Content, "ñ") != 300 {
		t.Fatal("letters were split")
	}
}

func TestTokens(t *testing.T) {
	x := strings.Repeat("aB3", 16)
	for in, want := range map[string]string{
		"cfut_" + x: "cfut_" + x + "|", " cfat_" + x + "\n": "cfat_" + x + "|", "Bearer " + x: x + "|", x: x + "|",
		`curl "https://api.cloudflare.com/x" -H "Authorization: Bearer cfut_` + x + `"`: "cfut_" + x + "|",
		"cfk_" + x: "|key", strings.Repeat("0123456789abc", 3)[:37]: "|key",
		"cfut_short": "|format", strings.Repeat("a1", 16): "|format", "": "|format", "with spaces " + x: "|format",
	} {
		if token, problem := CleanToken(in); token+"|"+problem != want {
			t.Errorf("%q: %s|%s", in, token, problem)
		}
	}
	// The reason Cloudflare gives must reach the person.
	for verify, want := range map[string]error{`{"success":true,"result":{"status":"active"}}`: ErrPermission, `{"success":true,"result":{"status":"disabled"}}`: ErrToken, `{"success":false,"errors":[{"code":1000,"message":"Invalid API Token"}]}`: ErrToken} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/user/tokens/verify" {
				io.WriteString(w, verify)
				return
			}
			w.WriteHeader(403)
			io.WriteString(w, `{"success":false,"errors":[{"code":9109,"message":"Unauthorized to access requested resource"}]}`)
		}))
		if _, e := (Cloudflare{Base: s.URL, Token: "x"}).Check(context.Background()); !errors.Is(e, want) || !strings.Contains(e.Error(), "9109") && !strings.Contains(e.Error(), "disabled") {
			t.Error(verify, e)
		}
		s.Close()
	}
}
