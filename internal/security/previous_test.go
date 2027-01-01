package security

import (
	"bytes"
	"encoding/base64"
	"io"
	"testing"
)

func TestPreviousKey(t *testing.T) {
	one, two := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)), base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{2}, 32))
	old, _ := NewVault(one)
	now, _ := NewVault(two)
	sealed, _ := old.Seal("a", []byte("secret"))
	if _, e := now.Open("a", sealed); e == nil {
		t.Fatal("opened without the key")
	}
	both, e := now.WithPrevious(one)
	if e != nil {
		t.Fatal(e)
	}
	if plain, e := both.Open("a", sealed); e != nil || string(plain) != "secret" {
		t.Fatal(e)
	}
	next, changed, e := both.Reseal("a", sealed)
	if e != nil || !changed {
		t.Fatal(e)
	}
	if plain, e := now.Open("a", next); e != nil || string(plain) != "secret" {
		t.Fatal("still needs the old key", e)
	}
	if _, changed, e = both.Reseal("a", next); e != nil || changed {
		t.Fatal("changed twice", e)
	}
	if _, _, e = both.Reseal("b", sealed); e == nil {
		t.Fatal("accepted another label")
	}
	if _, e = now.WithPrevious(two); e == nil {
		t.Fatal("the same key twice")
	}
	file := func(v *Vault) *bytes.Reader {
		b := &bytes.Buffer{}
		w, _ := v.SealWriter("x", b)
		w.Write([]byte("copy"))
		w.Close()
		return bytes.NewReader(b.Bytes())
	}
	if !both.NeedsPrevious(file(old)) || both.NeedsPrevious(file(now)) || both.NeedsPrevious(bytes.NewReader([]byte("x"))) {
		t.Fatal("wrong answer about files")
	}
	r, _, e := both.SealedReader(file(old))
	if e != nil {
		t.Fatal(e)
	}
	if b, e := io.ReadAll(r); e != nil || string(b) != "copy" {
		t.Fatal(e)
	}
}
