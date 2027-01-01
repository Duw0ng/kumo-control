package security

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// Each hash needs about 64 MiB, so only two run at once.
var hashing = make(chan struct{}, 2)

// HashPassword returns a random salt followed by the key.
func HashPassword(password string) ([]byte, error) {
	salt := make([]byte, 16)
	if _, e := rand.Read(salt); e != nil {
		return nil, e
	}
	hashing <- struct{}{}
	defer func() { <-hashing }()
	key, e := passphraseKey(password, salt)
	return append(salt, key...), e
}

// CheckPassword takes the same time when there is no hash, so that the answer
// does not tell which accounts exist.
func CheckPassword(password string, hash []byte) bool {
	known := len(hash) == 48
	if !known {
		hash = make([]byte, 48)
	}
	hashing <- struct{}{}
	defer func() { <-hashing }()
	key, e := passphraseKey(password, hash[:16])
	return e == nil && subtle.ConstantTimeCompare(key, hash[16:]) == 1 && known
}

// Without characters that look alike.
const readable = "abcdefghjkmnpqrstuvwxyz23456789"

// ReadableSecret is meant to be copied by a person: groups of four characters.
func ReadableSecret(groups int) (string, error) {
	out := []string{}
	for range groups {
		part := ""
		for range 4 {
			n, e := rand.Int(rand.Reader, big.NewInt(int64(len(readable))))
			if e != nil {
				return "", e
			}
			part += string(readable[n.Int64()])
		}
		out = append(out, part)
	}
	return strings.Join(out, "-"), nil
}

// MAC derives a value that only this installation can compute.
func (v *Vault) MAC(label, data string) []byte {
	m := hmac.New(sha256.New, v.mac)
	fmt.Fprintf(m, "%d:%s%s", len(label), label, data)
	return m.Sum(nil)
}

const totpStep = 30

func NewTOTP() ([]byte, error) {
	secret := make([]byte, 20)
	_, e := rand.Read(secret)
	return secret, e
}
func TOTPText(secret []byte) string {
	return base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(secret)
}

// TOTPCode is RFC 6238 with the values every authenticator application uses.
func TOTPCode(secret []byte, step int64) string {
	m := hmac.New(sha1.New, secret)
	binary.Write(m, binary.BigEndian, step)
	sum := m.Sum(nil)
	at := sum[len(sum)-1] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[at:])&0x7fffffff)%1000000)
}

// CheckTOTP accepts the current code and its neighbours, for clocks that differ
// a little. The step returned must be stored: each code works once.
func CheckTOTP(secret []byte, code string, now time.Time) (int64, bool) {
	code = strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	step := now.Unix() / totpStep
	for _, s := range []int64{step, step - 1, step + 1} {
		if subtle.ConstantTimeCompare([]byte(TOTPCode(secret, s)), []byte(code)) == 1 {
			return s, true
		}
	}
	return 0, false
}
