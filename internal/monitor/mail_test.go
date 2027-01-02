package monitor

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"mime"
	"net"
	"net/http/httptest"
	"net/mail"
	"strings"
	"testing"
	"time"

	"github.com/Duw0ng/kumo-control/internal/model"
	"github.com/Duw0ng/kumo-control/internal/security"
)

// fakeMail speaks enough SMTP for one client at a time.
type fakeMail struct {
	net.Listener
	cert     *tls.Config
	implicit bool   // encrypted from the first byte
	auth     string // ways to sign in that it offers
	noTLS    bool
	refuse   string // recipient that it does not accept
	plain    chan string
	got      chan string
}

func (f *fakeMail) serve() {
	for {
		c, e := f.Accept()
		if e != nil {
			return
		}
		go f.talk(c)
	}
}
func (f *fakeMail) talk(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	safe := f.implicit
	if safe {
		c = tls.Server(c, f.cert)
	}
	r := bufio.NewReader(c)
	say := func(s string) { c.Write([]byte(s + "\r\n")) }
	line := func() string { s, _ := r.ReadString('\n'); return strings.TrimSpace(s) }
	word := func(s string) string { b, _ := base64.StdEncoding.DecodeString(s); return string(b) }
	say("220 lab")
	for {
		l := line()
		switch {
		case l == "":
			return
		case strings.HasPrefix(l, "EHLO"):
			say("250-lab")
			if !safe && !f.noTLS {
				say("250-STARTTLS")
			}
			say("250 AUTH " + f.auth)
		case l == "STARTTLS":
			say("220 go")
			c = tls.Server(c, f.cert)
			r, safe = bufio.NewReader(c), true
		case strings.HasPrefix(l, "AUTH"):
			if !safe {
				f.plain <- l
			}
			user, password := "", ""
			if p, ok := strings.CutPrefix(l, "AUTH PLAIN "); ok {
				parts := strings.Split(word(p), "\x00")
				user, password = parts[1], parts[2]
			} else {
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Username:")))
				user = word(line())
				say("334 " + base64.StdEncoding.EncodeToString([]byte("Password:")))
				password = word(line())
			}
			if user != "ana" || password != "secreto" {
				say("535 no, ana / secreto")
				continue
			}
			say("235 ok")
		case strings.HasPrefix(l, "RCPT") && f.refuse != "" && strings.Contains(l, f.refuse):
			say("550 no")
		case l == "DATA":
			say("354 go")
			var b strings.Builder
			for {
				s, e := r.ReadString('\n')
				if e != nil || s == ".\r\n" {
					break
				}
				b.WriteString(s)
			}
			f.got <- b.String()
			say("250 ok")
		default:
			say("250 ok")
		}
	}
}

func TestMail(t *testing.T) {
	web := httptest.NewTLSServer(nil) // only for its certificate, of example.com
	defer web.Close()
	pool := x509.NewCertPool()
	pool.AddCert(web.Certificate())
	oldAddress, oldTLS := mailAddress, mailTLS
	defer func() { mailAddress, mailTLS = oldAddress, oldTLS }()
	mailTLS = func(host string) *tls.Config { return &tls.Config{ServerName: host, RootCAs: pool} }
	start := func(f fakeMail) *fakeMail {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		f.Listener, f.cert, f.got, f.plain = l, &tls.Config{Certificates: web.TLS.Certificates}, make(chan string, 1), make(chan string, 1)
		go f.serve()
		t.Cleanup(func() { l.Close() })
		mailAddress = func(Mail) string { return l.Addr().String() }
		return &f
	}
	vault, _ := security.NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	db := &keyed{memory: &memory{}, values: map[string][]byte{}}
	n := NewNotifier(db, vault)
	ctx := context.Background()
	c := Mail{Host: "example.com", Port: 587, User: "ana", Password: "secreto", From: "kumo@example.com", To: []string{"ana@example.com", "b@example.com"}, Lang: "ja"}
	text := Text("ja", "VM", model.Alert{Kind: model.AlertDown, Target: "crafty_container"}, true)
	for _, way := range []fakeMail{{auth: "PLAIN LOGIN"}, {auth: "LOGIN"}, {auth: "LOGIN PLAIN", implicit: true}} {
		f := start(way)
		c.Port = 587
		if way.implicit {
			c.Port = 465
		}
		if e := n.PostMail(ctx, c, text); e != nil {
			t.Fatal(way.auth, e)
		}
		m, e := mail.ReadMessage(strings.NewReader(<-f.got))
		if e != nil {
			t.Fatal(e)
		}
		subject, e := new(mime.WordDecoder).DecodeHeader(m.Header.Get("Subject"))
		if e != nil || subject != "[Kumo] 🔴 VM — コンテナが停止しています: crafty_container" {
			t.Fatal(subject, e)
		}
		if to, e := m.Header.AddressList("To"); e != nil || len(to) != 2 {
			t.Fatal(to, e)
		}
	}
	// The password never goes without encryption, and nothing repeats the answer.
	f := start(fakeMail{auth: "PLAIN LOGIN", noTLS: true})
	c.Port = 587
	if e := n.PostMail(ctx, c, "x"); !errors.Is(e, ErrMailReach) || len(f.plain) != 0 {
		t.Fatal(e)
	}
	start(fakeMail{auth: "PLAIN"})
	bad := c
	bad.Password = "otra"
	if e := n.PostMail(ctx, bad, "x"); !errors.Is(e, ErrMailLogin) || strings.Contains(e.Error(), "secreto") {
		t.Fatal(e)
	}
	start(fakeMail{auth: "PLAIN", refuse: "b@example.com"})
	if e := n.PostMail(ctx, c, "x"); !errors.Is(e, ErrMailRefused) {
		t.Fatal(e)
	}
	start(fakeMail{auth: "PLAIN"})
	bad = c
	bad.Host = "other.test" // the certificate is of another name
	if e := n.PostMail(ctx, bad, "x"); !errors.Is(e, ErrMailReach) {
		t.Fatal(e)
	}
	if e := n.SaveMail(ctx, &c); e != nil || strings.Contains(string(db.values[settingMail]), "secreto") {
		t.Fatal("password not encrypted", e)
	}
	if got, e := n.LoadMail(ctx); e != nil || got.Password != "secreto" || len(got.To) != 2 {
		t.Fatal(got, e)
	}
	for name, change := range map[string]func(*Mail){
		"port": func(c *Mail) { c.Port = 80 }, "host": func(c *Mail) { c.Host = "a b" }, "nobody": func(c *Mail) { c.To = nil },
		"lines": func(c *Mail) { c.To = []string{"a@example.com\r\nBcc: x@example.com"} }, "name": func(c *Mail) { c.From = "Ana <a@example.com>" },
		"half": func(c *Mail) { c.Password = "" }, "many": func(c *Mail) { c.To = strings.Fields(strings.Repeat("a@example.com ", 6)) },
	} {
		x := c
		change(&x)
		if ValidMail(x) {
			t.Error("accepted", name)
		}
	}
}
