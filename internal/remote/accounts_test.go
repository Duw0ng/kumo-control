package remote

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
)

func someKey(t *testing.T) (string, string) {
	t.Helper()
	pub, _, _ := ed25519.GenerateKey(rand.Reader)
	k, e := ssh.NewPublicKey(pub)
	if e != nil {
		t.Fatal(e)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(k))), ssh.FingerprintSHA256(k)
}

func TestAccounts(t *testing.T) {
	kumo, kumoPrint := someKey(t)
	other, otherPrint := someKey(t)
	b := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	now := time.Unix(1798800000, 0)
	list, e := parseAccounts("@me ubuntu\n@user|root|0|/root|root||"+"|"+b("")+"\n@user|ubuntu|1001|/home/ubuntu|ubuntu sudo docker|||"+b(kumo+" kumo\n# note\n"+other+" ana@pc")+"\n@user|ana|1002|/home/ana|ana|1|1|"+b(`command="x" `+other)+"\n@user|bad|x|||||\n", kumoPrint, now)
	if e != nil || len(list) != 3 {
		t.Fatal(list, e)
	}
	u, ana := list[1], list[2]
	if !u.Current || !u.Admin || !u.Docker || u.Locked || len(u.Keys) != 2 || !u.Keys[0].Kumo || u.Keys[1].Kumo || u.Keys[1].Comment != "ana@pc" || u.Keys[1].Fingerprint != otherPrint {
		t.Errorf("%+v", u)
	}
	if ana.Current || !ana.Admin || !ana.Locked || len(ana.Keys) != 1 {
		t.Errorf("%+v", ana)
	}
	if _, e := parseAccounts("@sudo\n", "", now); !errors.Is(e, ErrServiceSudo) {
		t.Error(e)
	}
	for _, c := range []struct {
		change model.LinuxChange
		want   error
	}{
		{model.LinuxChange{Action: "create", Name: "ana"}, ErrUserTaken},
		{model.LinuxChange{Action: "create", Name: "Ana; rm"}, ErrUserName},
		{model.LinuxChange{Action: "create", Name: "-x"}, ErrUserName},
		{model.LinuxChange{Action: "create", Name: "leo", Key: "nope"}, ErrUserKey},
		{model.LinuxChange{Action: "create", Name: "leo", Key: other, Admin: true}, nil},
		{model.LinuxChange{Action: "lock", Name: "ubuntu"}, ErrUserCore},
		{model.LinuxChange{Action: "delete", Name: "ubuntu"}, ErrUserCore},
		{model.LinuxChange{Action: "delete", Name: "root"}, ErrUserCore},
		{model.LinuxChange{Action: "delete", Name: "ana"}, nil},
		{model.LinuxChange{Action: "unkey", Name: "ubuntu", Key: kumoPrint}, ErrUserCore},
		{model.LinuxChange{Action: "unkey", Name: "ubuntu", Key: otherPrint}, nil},
		{model.LinuxChange{Action: "unkey", Name: "ana", Key: kumoPrint}, ErrUserGone},
		{model.LinuxChange{Action: "key", Name: "nobody", Key: other}, ErrUserGone},
		{model.LinuxChange{Action: "explode", Name: "ana"}, ErrUserName},
	} {
		if _, e := accountScript(list, c.change); !errors.Is(e, c.want) {
			t.Errorf("%+v: %v", c.change, e)
		}
	}
	for _, bad := range []string{`command="rm" ` + other, other + "\n" + kumo, "", "ssh-rsa AAAA"} {
		if _, _, e := publicKey(bad); e == nil {
			t.Error("accepted", bad)
		}
	}
	if line, print, e := publicKey("  " + other + " it's me\n"); e != nil || print != otherPrint || line != other+" it's me" {
		t.Error(line, e)
	}
}

func TestDatabaseOrders(t *testing.T) {
	d := model.NewDatabase{Database: "my_shop", User: "shop", Password: "p"}
	if s := databaseOrders(model.EngineMySQL, d); !strings.Contains(s, "grant all privileges on `my\\_shop`.* to 'shop'@'%'") {
		t.Error(s)
	}
	if s := databaseOrders(model.EnginePostgres, d); !strings.Contains(s, `create database "my_shop" owner "shop"`) || strings.Index(s, "log_statement") > strings.Index(s, "password") {
		t.Error(s)
	}
	a, e := newPassword()
	b, _ := newPassword()
	if e != nil || len(a) != 28 || a == b || strings.Trim(a, "ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789") != "" {
		t.Error(a, b, e)
	}
	for name, want := range map[string]bool{"shop": true, "a_1": true, "1a": false, "A": false, `a"; drop`: false, "": false, "a-b": false} {
		if sqlName.MatchString(name) != want {
			t.Error(name)
		}
	}
}

func TestDescribeCertificate(t *testing.T) {
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	now := time.Now()
	make := func(name string, to time.Time) *x509.Certificate {
		x := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{Organization: []string{"Lab"}}, DNSNames: []string{name}, NotBefore: now.Add(-48 * time.Hour), NotAfter: to, IsCA: true, BasicConstraintsValid: true, KeyUsage: x509.KeyUsageCertSign}
		raw, e := x509.CreateCertificate(rand.Reader, x, x, &key.PublicKey, key)
		if e != nil {
			t.Fatal(e)
		}
		c, _ := x509.ParseCertificate(raw)
		return c
	}
	good, old, wrong := make("a.test", now.Add(time.Hour)), make("a.test", now.Add(-time.Hour)), make("b.test", now.Add(time.Hour))
	certificateRoots = x509.NewCertPool()
	defer func() { certificateRoots = nil }()
	certificateRoots.AddCert(good)
	certificateRoots.AddCert(wrong)
	for want, c := range map[string]*x509.Certificate{"": good, "expired": old, "name": wrong} {
		if got := describeCertificate("a.test", []*x509.Certificate{c}, now); got.Error != want || got.Issuer != "Lab" || got.Expires == nil {
			t.Errorf("%q: %+v", want, got)
		}
	}
	certificateRoots = x509.NewCertPool()
	if got := describeCertificate("a.test", []*x509.Certificate{good}, now); got.Error != "unknown" {
		t.Errorf("%+v", got)
	}
}

func TestDropOrders(t *testing.T) {
	for _, x := range []struct {
		engine string
		d      model.DropDatabase
		want   string
	}{
		{model.EnginePostgres, model.DropDatabase{Database: "Shop-1"}, "drop database \"Shop-1\";\n"},
		{model.EnginePostgres, model.DropDatabase{User: "shop"}, "drop role \"shop\";\n"},
		{model.EngineMySQL, model.DropDatabase{Database: "shop"}, "drop database `shop`;\n"},
		{model.EngineMySQL, model.DropDatabase{User: "shop", Host: "10.0.%"}, "drop user 'shop'@'10.0.%';\n"},
	} {
		if got := dropOrders(x.engine, x.d); got != x.want {
			t.Error(got)
		}
	}
	for name, want := range map[string]bool{"Shop-1": true, "a.b": true, `a"b`: false, "a`b": false, "a'b": false, "a b": false, "-a": false, "": false, "a\\": false} {
		if knownName.MatchString(name) != want {
			t.Error(name)
		}
	}
	if knownHost.MatchString("a'b") {
		t.Error("host")
	}
}
