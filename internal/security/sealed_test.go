package security

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"testing"
)

func testVault(t *testing.T, fill byte) *Vault {
	v, e := NewVault(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32)))
	if e != nil {
		t.Fatal(e)
	}
	return v
}

func TestSealedFile(t *testing.T) {
	v := testVault(t, 1)
	for _, size := range []int{0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 3*chunkSize + 7} {
		data := make([]byte, size)
		rand.Read(data)
		var file bytes.Buffer
		w, e := v.SealWriter("abc", &file)
		if e != nil {
			t.Fatal(e)
		}
		for rest := data; len(rest) > 0; {
			n := min(len(rest), 5000)
			if _, e = w.Write(rest[:n]); e != nil {
				t.Fatal(e)
			}
			rest = rest[n:]
		}
		if e = w.Close(); e != nil {
			t.Fatal(e)
		}
		raw := file.Bytes()
		read := func(v *Vault, raw []byte) ([]byte, error) {
			r, id, e := v.SealedReader(bytes.NewReader(raw))
			if e != nil {
				return nil, e
			}
			if id != "abc" {
				t.Fatal(id)
			}
			return io.ReadAll(r)
		}
		if got, e := read(v, raw); e != nil || !bytes.Equal(got, data) {
			t.Fatal(size, e)
		}
		if size > 100 && bytes.Contains(raw, data[:50]) {
			t.Fatal("not encrypted")
		}
		if _, e := read(testVault(t, 2), raw); !errors.Is(e, ErrSealed) {
			t.Fatal("wrong key", e)
		}
		head := len(raw) - (size + 16*max(1, (size+chunkSize-1)/chunkSize))
		damaged := map[string][]byte{"cut": raw[:len(raw)-1], "extended": append(bytes.Clone(raw), 0), "empty": raw[:head]}
		flipped := bytes.Clone(raw)
		flipped[len(flipped)-1] ^= 1
		damaged["flipped"] = flipped
		if size > chunkSize {
			step := chunkSize + 16
			damaged["last chunk removed"] = raw[:head+step*((len(raw)-head-1)/step)]
		}
		if size > 2*chunkSize {
			step := chunkSize + 16
			swapped := bytes.Clone(raw)
			copy(swapped[head:], raw[head+step:head+2*step])
			copy(swapped[head+step:], raw[head:head+step])
			damaged["swapped"] = swapped
		}
		for name, bad := range damaged {
			if _, e := read(v, bad); !errors.Is(e, ErrSealed) {
				t.Fatal(size, name, "accepted", e)
			}
		}
	}
}
