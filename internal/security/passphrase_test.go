package security

import (
	"bytes"
	"errors"
	"testing"
)

func TestPassphrase(t *testing.T) {
	file, e := SealPassphrase("correct horse battery", []byte("SECRET"))
	if e != nil || bytes.Contains(file, []byte("SECRET")) {
		t.Fatal(e)
	}
	if got, e := OpenPassphrase("correct horse battery", file); e != nil || string(got) != "SECRET" {
		t.Fatal(got, e)
	}
	bad := bytes.Clone(file)
	bad[len(bad)-1] ^= 1
	for name, try := range map[string]func() ([]byte, error){
		"wrong passphrase": func() ([]byte, error) { return OpenPassphrase("correct horse batterx", file) },
		"damaged":          func() ([]byte, error) { return OpenPassphrase("correct horse battery", bad) },
		"short":            func() ([]byte, error) { return OpenPassphrase("correct horse battery", file[:20]) },
	} {
		if _, e := try(); !errors.Is(e, ErrPassphrase) {
			t.Error(name, e)
		}
	}
}
