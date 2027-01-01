package security

import (
	"crypto/rand"
	"errors"

	"golang.org/x/crypto/scrypt"
)

const (
	passphraseMagic = "KUMOCFG1"
	MinPassphrase   = 12
)

var ErrPassphrase = errors.New("wrong passphrase or damaged file")

func passphraseKey(passphrase string, salt []byte) ([]byte, error) {
	return scrypt.Key([]byte(passphrase), salt, 1<<16, 8, 1, 32) // about 64 MiB
}

// SealPassphrase protects data that must be readable on another installation,
// where the master key is different.
func SealPassphrase(passphrase string, plain []byte) ([]byte, error) {
	random := make([]byte, 16+12)
	if _, e := rand.Read(random); e != nil {
		return nil, e
	}
	key, e := passphraseKey(passphrase, random[:16])
	if e != nil {
		return nil, e
	}
	aead, e := newGCM(key)
	if e != nil {
		return nil, e
	}
	out := append([]byte(passphraseMagic), random...)
	return aead.Seal(out, random[16:], plain, []byte(passphraseMagic)), nil
}

func OpenPassphrase(passphrase string, file []byte) ([]byte, error) {
	head := len(passphraseMagic)
	if len(file) < head+28 || string(file[:head]) != passphraseMagic {
		return nil, ErrPassphrase
	}
	key, e := passphraseKey(passphrase, file[head:head+16])
	if e != nil {
		return nil, e
	}
	aead, e := newGCM(key)
	if e != nil {
		return nil, e
	}
	plain, e := aead.Open(nil, file[head+16:head+28], file[head+28:], []byte(passphraseMagic))
	if e != nil {
		return nil, ErrPassphrase
	}
	return plain, nil
}
