package security

import (
	"bytes"
	"encoding/base64"
	"strings"
	"testing"
	"time"
)

func TestPasswords(t *testing.T) {
	a, e := HashPassword("correct horse battery")
	b, _ := HashPassword("correct horse battery")
	if e != nil || bytes.Equal(a, b) {
		t.Fatal("no salt", e)
	}
	if !CheckPassword("correct horse battery", a) || CheckPassword("correct horse batterz", a) || CheckPassword("", nil) || CheckPassword("x", a[:20]) {
		t.Fatal("wrong answer")
	}
	s, e := ReadableSecret(5)
	if e != nil || len(s) != 24 || strings.Count(s, "-") != 4 {
		t.Fatal(s, e)
	}
}

// Vectors of RFC 6238, cut to six digits.
func TestTOTP(t *testing.T) {
	secret := []byte("12345678901234567890")
	for at, code := range map[int64]string{59: "287082", 1111111109: "081804", 1234567890: "005924", 20000000000: "353130"} {
		if got := TOTPCode(secret, at/30); got != code {
			t.Error(at, got)
		}
	}
	now := time.Unix(1234567890, 0)
	if step, ok := CheckTOTP(secret, " 005 924", now.Add(30*time.Second)); !ok || step != 1234567890/30 {
		t.Error(step, ok)
	}
	for _, bad := range []string{"", "005925", "05924", "287082"} {
		if _, ok := CheckTOTP(secret, bad, now); ok {
			t.Error("accepted", bad)
		}
	}
	if _, ok := CheckTOTP(secret, "005924", now.Add(90*time.Second)); ok {
		t.Error("old code accepted")
	}
}

func TestMAC(t *testing.T) {
	one, _ := NewVault(base64.StdEncoding.EncodeToString(make([]byte, 32)))
	two, _ := NewVault(base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{1}, 32)))
	if bytes.Equal(one.MAC("a", "x"), two.MAC("a", "x")) || bytes.Equal(one.MAC("a", "bx"), one.MAC("ab", "x")) || !bytes.Equal(one.MAC("a", "x"), one.MAC("a", "x")) {
		t.Fatal("wrong MAC")
	}
}
