package oracle

import (
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/oracle/oracletest"
)

const ip = "203.0.113.9"

func connect(t *testing.T) (*Client, *oracletest.Cloud) {
	t.Helper()
	cloud := oracletest.New(ip)
	server := httptest.NewServer(cloud)
	t.Cleanup(server.Close)
	a, e := Parse(cloud.Config, cloud.Key)
	if e != nil {
		t.Fatal(e)
	}
	c, e := New(a)
	if e != nil || c.base != "https://iaas.sa-saopaulo-1.oraclecloud.com/20160918" {
		t.Fatal(c.base, e)
	}
	c.base, c.wait = server.URL+"/20160918", time.Millisecond
	return c, cloud
}

func TestParse(t *testing.T) {
	cloud, other := oracletest.New(ip), oracletest.New(ip)
	if _, e := Parse(cloud.Config, other.Key); !errors.Is(e, ErrPair) {
		t.Error("another key", e)
	}
	if _, e := Parse(cloud.Config, "x"); !errors.Is(e, ErrKey) {
		t.Error(e)
	}
	if _, e := Parse(cloud.Config, "-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----"); !errors.Is(e, ErrKey) {
		t.Error("public half", e)
	}
	for _, bad := range []string{"", strings.Replace(cloud.Config, "sa-saopaulo-1", "x.evil.com/", 1), strings.Replace(cloud.Config, "ocid1.user.", "ocid1.group.", 1), strings.Replace(cloud.Config, "tenancy=", "ten=", 1)} {
		if _, e := Parse(bad, cloud.Key); !errors.Is(e, ErrConfig) {
			t.Error(bad, e)
		}
	}
	if _, e := Parse(strings.ReplaceAll(cloud.Config, "\n", "\r\n"), strings.ReplaceAll(cloud.Key, "\n", "\r\n")); e != nil {
		t.Error("copied on Windows", e)
	}
}

func TestOpenAndClose(t *testing.T) {
	c, cloud := connect(t)
	cloud.Attached = []string{}
	rules, e := c.Rules(t.Context(), ip)
	if e != nil || len(rules) != 2 || rules[0].Port != "22" || rules[0].From != "" || rules[0].ID != "" || rules[1].Proto != "other" {
		t.Fatalf("%+v %v", rules, e)
	}
	for _, r := range []model.FirewallRule{{Port: "8080", Proto: "tcp"}, {Port: "6000:6010", Proto: "udp", From: "198.51.100.7"}, {Port: "8080", Proto: "tcp"}, {Port: "5432", Proto: "tcp", From: "10.1.2.3/8"}, {Port: "22", Proto: "tcp"}} {
		if rules, e = c.Open(t.Context(), ip, r); e != nil {
			t.Fatal(r, e)
		}
	}
	if len(rules) != 5 || len(cloud.Groups) != 1 || len(cloud.Attached) != 1 || len(cloud.Groups[0].Rules) != 3 || cloud.Groups[0].Name != "kumo-"+strings.Repeat("a", 8)+"card" {
		t.Fatalf("%+v %+v", rules, cloud.Groups[0])
	}
	find := func(port string) model.CloudRule {
		for _, r := range rules {
			if r.Port == port {
				return r
			}
		}
		t.Fatal("missing", port)
		return model.CloudRule{}
	}
	if x := find("6000:6010"); x.From != "198.51.100.7/32" || x.Proto != "udp" || x.ID == "" {
		t.Error(x)
	}
	if find("5432").From != "10.0.0.0/8" {
		t.Error("Oracle refuses loose bits", find("5432"))
	}
	if _, e = c.Close(t.Context(), ip, "", 22); !errors.Is(e, ErrNotOurs) {
		t.Error("the rule of SSH", e)
	}
	if _, e = c.Close(t.Context(), ip, "FFFFFF", 22); !errors.Is(e, ErrNotOurs) {
		t.Error(e)
	}
	if _, e = c.Close(t.Context(), ip, find("8080").ID, 8080); !errors.Is(e, ErrSSH) {
		t.Error(e)
	}
	if e = c.Check(t.Context()); e != nil {
		t.Error(e)
	}
	if rules, e = c.Close(t.Context(), ip, find("8080").ID, 22); e != nil || len(rules) != 4 {
		t.Fatal(rules, e)
	}
	for _, x := range cloud.Log {
		if strings.HasPrefix(x, "PUT /securityLists") || strings.HasPrefix(x, "DELETE") {
			t.Fatal("touched what is not Kumo's", x)
		}
	}
}

func TestOracleRefusals(t *testing.T) {
	c, cloud := connect(t)
	want := model.FirewallRule{Port: "80", Proto: "tcp"}
	if _, e := c.Rules(t.Context(), "198.51.100.1"); !errors.Is(e, ErrNotHere) {
		t.Error(e)
	}
	cloud.Attached = []string{"a", "b", "c", "d", "e"}
	cloud.Deny = "GET /networkSecurityGroups/"
	if _, e := c.Rules(t.Context(), ip); !errors.Is(e, ErrDenied) {
		t.Error(e)
	}
	cloud.Deny, cloud.Attached = "", nil
	cloud.Race = true
	if _, e := c.Open(t.Context(), ip, want); !errors.Is(e, ErrChanged) || len(cloud.Attached) != 0 {
		t.Error("somebody else's change was lost", e)
	}
	// Trying again uses the group and the rule that were left.
	if rules, e := c.Open(t.Context(), ip, want); e != nil || len(cloud.Groups) != 1 || len(cloud.Groups[0].Rules) != 1 || len(rules) != 3 {
		t.Error(e, cloud.Groups)
	}
	cloud.Attached = []string{"a", "b", "c", "d", "e"}
	for i, n := range []string{"a", "b", "c", "d", "e"} {
		cloud.Groups = append(cloud.Groups, &oracletest.Group{ID: n, Name: strings.Repeat("x", i+1), State: "AVAILABLE"})
	}
	if _, e := c.Open(t.Context(), ip, model.FirewallRule{Port: "81", Proto: "tcp"}); !errors.Is(e, ErrFull) {
		t.Error(e)
	}
	c.now = func() time.Time { return time.Now().Add(-time.Hour) }
	if _, e := c.Rules(t.Context(), ip); !errors.Is(e, ErrLogin) || !errors.Is(c.Check(t.Context()), ErrLogin) {
		t.Error(e)
	}
}
