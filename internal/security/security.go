package security

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
)

type Vault struct {
	aead cipher.AEAD
	mac  []byte
	old  *Vault // only opens what was sealed before changing the key
}

func NewVault(encoded string) (*Vault, error) {
	key, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(key) != 32 {
		return nil, errors.New("KUMO_MASTER_KEY must be 32 random bytes in standard base64")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte("kumo mac key"))
	return &Vault{aead: aead, mac: mac.Sum(nil)}, nil
}

// WithPrevious also opens what an earlier master key sealed. Nothing new is
// sealed with it.
func (v *Vault) WithPrevious(encoded string) (*Vault, error) {
	old, e := NewVault(encoded)
	if e != nil {
		return nil, errors.New("KUMO_PREVIOUS_MASTER_KEY must be 32 random bytes in standard base64")
	}
	if hmac.Equal(old.mac, v.mac) {
		return nil, errors.New("KUMO_PREVIOUS_MASTER_KEY is the same as KUMO_MASTER_KEY")
	}
	return &Vault{v.aead, v.mac, old}, nil
}

// Reseal passes a secret from the previous key to the present one. changed is
// false when it already was.
func (v *Vault) Reseal(id string, sealed []byte) (out []byte, changed bool, e error) {
	if _, e = v.open(id, sealed); e == nil {
		return sealed, false, nil
	}
	plain, e := v.Open(id, sealed)
	if e != nil {
		return nil, false, e
	}
	defer clear(plain)
	out, e = v.Seal(id, plain)
	return out, true, e
}
func (v *Vault) Seal(id string, plain []byte) ([]byte, error) {
	nonce := make([]byte, v.aead.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return nil, err
	}
	return v.aead.Seal(nonce, nonce, plain, []byte(id)), nil
}
func (v *Vault) Open(id string, encrypted []byte) ([]byte, error) {
	plain, e := v.open(id, encrypted)
	if e != nil && v.old != nil {
		return v.old.open(id, encrypted)
	}
	return plain, e
}
func (v *Vault) open(id string, encrypted []byte) ([]byte, error) {
	n := v.aead.NonceSize()
	if len(encrypted) < n {
		return nil, errors.New("invalid encrypted key")
	}
	return v.aead.Open(nil, encrypted[:n], encrypted[n:], []byte(id))
}
func RandomID() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
