package monitor

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const settingMail = "notify.mail"

var (
	mailHost  = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$`)
	mailPorts = []int{465, 587, 2525, 25}

	ErrMailInvalid = errors.New("check the server and the addresses")
	ErrMailReach   = errors.New("the mail server did not answer with a secure connection")
	ErrMailLogin   = errors.New("the mail server refused the user or the password")
	ErrMailRefused = errors.New("the mail server refused the message")

	// Replaced by the tests: where to connect, and who signs the certificate.
	mailAddress = func(c Mail) string { return net.JoinHostPort(c.Host, strconv.Itoa(c.Port)) }
	mailTLS     = func(host string) *tls.Config { return &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12} }
)

// Mail is the account that sends the alerts and who receives them. The
// connection is always encrypted: port 465 from the first byte, the others
// before the password.
type Mail struct {
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	User     string   `json:"user"` // empty: the server asks for none
	Password string   `json:"password"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	Lang     string   `json:"lang"`
}

// address accepts only the bare address, so nothing can add lines to a message.
func address(s string) bool {
	a, e := mail.ParseAddress(s)
	return e == nil && a.Name == "" && a.Address == s && len(s) <= 254 && !strings.ContainsAny(s, "\r\n<>\" ")
}

func ValidMail(c Mail) bool {
	if !mailHost.MatchString(c.Host) || !slices.Contains(mailPorts, c.Port) || !address(c.From) || len(c.To) == 0 || len(c.To) > 5 {
		return false
	}
	if len(c.User) > 254 || len(c.Password) > 500 || strings.ContainsAny(c.User+c.Password, "\r\n\x00") || (c.User == "") != (c.Password == "") {
		return false
	}
	return !slices.ContainsFunc(c.To, func(s string) bool { return !address(s) })
}

// loginAuth is the older way to send a password that some servers still need.
// It is used only after the connection is encrypted.
type loginAuth struct{ user, password string }

func (a loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS {
		return "", nil, ErrMailReach
	}
	return "LOGIN", nil, nil
}
func (a loginAuth) Next(from []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimRight(string(from), ": ")) {
	case "username", "user name":
		return []byte(a.user), nil
	case "password":
		return []byte(a.password), nil
	}
	return nil, ErrMailLogin
}

// PostMail sends a text. Its errors never repeat what the server said, which
// could hold the account.
func (n *Notifier) PostMail(ctx context.Context, c Mail, text string) error {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	conn, e := (&net.Dialer{Timeout: 10 * time.Second}).DialContext(ctx, "tcp", mailAddress(c))
	if e != nil {
		return ErrMailReach
	}
	defer conn.Close()
	end, _ := ctx.Deadline()
	conn.SetDeadline(end)
	// If Kumo closes, it does not wait for a server that says nothing.
	defer context.AfterFunc(ctx, func() { conn.Close() })()
	if c.Port == 465 {
		safe := tls.Client(conn, mailTLS(c.Host))
		if safe.HandshakeContext(ctx) != nil {
			return ErrMailReach
		}
		conn = safe
	}
	s, e := smtp.NewClient(conn, c.Host)
	if e != nil || s.Hello("kumo.local") != nil {
		return ErrMailReach
	}
	defer s.Close()
	if c.Port != 465 {
		if ok, _ := s.Extension("STARTTLS"); !ok || s.StartTLS(mailTLS(c.Host)) != nil {
			return ErrMailReach
		}
	}
	if c.User != "" {
		ok, ways := s.Extension("AUTH")
		if !ok {
			return ErrMailLogin
		}
		var auth smtp.Auth = loginAuth{c.User, c.Password}
		if slices.Contains(strings.Fields(strings.ToUpper(ways)), "PLAIN") {
			auth = smtp.PlainAuth("", c.User, c.Password, c.Host)
		}
		if e = s.Auth(auth); e != nil {
			var said *textproto.Error
			if errors.As(e, &said) || errors.Is(e, ErrMailLogin) {
				return ErrMailLogin
			}
			return ErrMailReach
		}
	}
	if s.Mail(c.From) != nil {
		return ErrMailRefused
	}
	for _, to := range c.To {
		if s.Rcpt(to) != nil {
			return ErrMailRefused
		}
	}
	w, e := s.Data()
	if e != nil {
		return ErrMailRefused
	}
	if _, e = w.Write(mailMessage(c, text, time.Now())); e != nil || w.Close() != nil {
		return ErrMailRefused
	}
	s.Quit() // it was already accepted
	return nil
}

func mailMessage(c Mail, text string, at time.Time) []byte {
	text = strings.NewReplacer("**", "", `\_`, "_", "\r", "", "\n", " ").Replace(text)
	subject := []rune(text)
	if len(subject) > 120 {
		subject = append(subject[:119], '…')
	}
	id := make([]byte, 12)
	rand.Read(id)
	_, domain, _ := strings.Cut(c.From, "@")
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: Kumo Control <%s>\r\nTo: %s\r\n", c.From, strings.Join(c.To, ", "))
	fmt.Fprintf(&b, "Subject: %s\r\n", mime.BEncoding.Encode("utf-8", "[Kumo] "+string(subject)))
	fmt.Fprintf(&b, "Date: %s\r\nMessage-ID: <%s@%s>\r\n", at.Format(time.RFC1123Z), hex.EncodeToString(id), domain)
	// Automatic answers ("I am on holidays") must not come back.
	b.WriteString("Auto-Submitted: auto-generated\r\nMIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	body := base64.StdEncoding.EncodeToString([]byte(text + "\r\n\r\n" + at.Format("2006-01-02 15:04 MST") + "\r\nKumo Control\r\n"))
	for len(body) > 76 {
		b.WriteString(body[:76] + "\r\n")
		body = body[76:]
	}
	b.WriteString(body + "\r\n")
	return b.Bytes()
}

func (n *Notifier) LoadMail(ctx context.Context) (*Mail, error) {
	sealed, e := n.Store.Setting(ctx, settingMail)
	if e != nil || len(sealed) == 0 {
		return nil, e
	}
	raw, e := n.Vault.Open(settingMail, sealed)
	if e != nil {
		return nil, e
	}
	var c Mail
	if e = json.Unmarshal(raw, &c); e != nil || !ValidMail(c) {
		return nil, errors.New("invalid stored mail account")
	}
	return &c, nil
}

// SaveMail stores the account, or removes it when c is nil.
func (n *Notifier) SaveMail(ctx context.Context, c *Mail) error {
	if c == nil {
		return n.Store.SetSetting(ctx, settingMail, nil)
	}
	raw, e := json.Marshal(c)
	if e != nil {
		return e
	}
	sealed, e := n.Vault.Seal(settingMail, raw)
	if e != nil {
		return e
	}
	return n.Store.SetSetting(ctx, settingMail, sealed)
}
