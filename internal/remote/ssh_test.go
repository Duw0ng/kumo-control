package remote

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"github.com/Duw0ng/kumo-control/internal/model"
	"golang.org/x/crypto/ssh"
	"net"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestSSHPinningBeforeAuthentication(t *testing.T) {
	_, hostPrivate, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	hostKey, e := ssh.NewSignerFromKey(hostPrivate)
	if e != nil {
		t.Fatal(e)
	}
	_, clientPrivate, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	block, e := ssh.MarshalPrivateKey(clientPrivate, "test")
	if e != nil {
		t.Fatal(e)
	}
	key := pem.EncodeToMemory(block)
	var auth atomic.Int32
	cfg := &ssh.ServerConfig{PublicKeyCallback: func(ssh.ConnMetadata, ssh.PublicKey) (*ssh.Permissions, error) { auth.Add(1); return nil, nil }}
	cfg.AddHostKey(hostKey)
	ln, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	defer ln.Close()
	go func() {
		for {
			conn, e := ln.Accept()
			if e != nil {
				return
			}
			go func() {
				defer conn.Close()
				sc, chans, reqs, e := ssh.NewServerConn(conn, cfg)
				if e != nil {
					return
				}
				defer sc.Close()
				go ssh.DiscardRequests(reqs)
				for ch := range chans {
					if ch.ChannelType() != "session" {
						ch.Reject(ssh.UnknownChannelType, "session only")
						continue
					}
					c, rs, e := ch.Accept()
					if e != nil {
						continue
					}
					go func() {
						defer c.Close()
						for r := range rs {
							if r.Type != "exec" {
								r.Reply(false, nil)
								continue
							}
							var cmd struct{ Command string }
							ssh.Unmarshal(r.Payload, &cmd)
							r.Reply(cmd.Command == "uname -s", nil)
							if cmd.Command == "uname -s" {
								c.Write([]byte("Linux\n"))
								c.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{0}))
							}
							return
						}
					}()
				}
			}()
		}
	}()
	s := model.Server{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Username: "test", Fingerprint: "SHA256:" + strings.Repeat("A", 43)}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if e = (SSH{}).Verify(ctx, s, key); !errors.Is(e, ErrIdentity) {
		t.Fatalf("wrong mismatch error %v", e)
	}
	if auth.Load() != 0 {
		t.Fatal("credentials sent to untrusted host")
	}
	s.Fingerprint = ssh.FingerprintSHA256(hostKey.PublicKey())
	if e = (SSH{}).Verify(ctx, s, key); e != nil {
		t.Fatal(e)
	}
	if auth.Load() == 0 {
		t.Fatal("authentication did not occur")
	}
}
