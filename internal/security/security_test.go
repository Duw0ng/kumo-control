package security

import (
	"bytes"
	"encoding/base64"
	"testing"
)

func TestVault(t *testing.T) {
	v, e := NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	if e != nil {
		t.Fatal(e)
	}
	a, e := v.Seal("server-a", []byte("private key"))
	if e != nil {
		t.Fatal(e)
	}
	b, e := v.Seal("server-a", []byte("private key"))
	if e != nil || bytes.Equal(a, b) {
		t.Fatal("nonce reuse")
	}
	p, e := v.Open("server-a", a)
	if e != nil || string(p) != "private key" {
		t.Fatal("round trip")
	}
	if _, e = v.Open("server-b", a); e == nil {
		t.Fatal("cross-server substitution")
	}
	a[len(a)-1] ^= 1
	if _, e = v.Open("server-a", a); e == nil {
		t.Fatal("tamper accepted")
	}
}
