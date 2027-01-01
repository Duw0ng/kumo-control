package security

import (
	"bufio"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"io"
)

// A sealed file is a sequence of AES-256-GCM chunks with its own random key,
// which travels in the header encrypted by the master key. The chunk number and
// a mark on the last one are part of each nonce, so chunks cannot be reordered,
// removed or cut off without the reader noticing.
const (
	sealedMagic = "KUMOBAK1"
	chunkSize   = 64 * 1024
	prefixSize  = 7
)

var ErrSealed = errors.New("damaged file or wrong master key")

func nonce(prefix []byte, n uint32, last bool) []byte {
	out := append(append(make([]byte, 0, 12), prefix...), 0, 0, 0, 0, 0)
	binary.BigEndian.PutUint32(out[prefixSize:], n)
	if last {
		out[11] = 1
	}
	return out
}

func newGCM(key []byte) (cipher.AEAD, error) {
	b, e := aes.NewCipher(key)
	if e != nil {
		return nil, e
	}
	return cipher.NewGCM(b)
}

type sealWriter struct {
	w      io.Writer
	aead   cipher.AEAD
	prefix []byte
	buf    []byte
	n      uint32
	closed bool
}

// SealWriter encrypts what is written. Close writes the last chunk and must be
// called; it does not close w.
func (v *Vault) SealWriter(id string, w io.Writer) (io.WriteCloser, error) {
	random := make([]byte, 32+prefixSize)
	if _, e := rand.Read(random); e != nil {
		return nil, e
	}
	key, prefix := random[:32], random[32:]
	sealed, e := v.Seal("file:"+id, key)
	if e != nil {
		return nil, e
	}
	aead, e := newGCM(key)
	if e != nil {
		return nil, e
	}
	header := append([]byte(sealedMagic), byte(len(id)))
	header = append(append(append(append(header, id...), byte(len(sealed))), sealed...), prefix...)
	if len(id) > 255 {
		return nil, errors.New("invalid file ID")
	}
	if _, e = w.Write(header); e != nil {
		return nil, e
	}
	return &sealWriter{w: w, aead: aead, prefix: prefix}, nil
}

func (s *sealWriter) flush(last bool) error {
	size := min(len(s.buf), chunkSize)
	if s.n == 1<<32-1 {
		return errors.New("file too large")
	}
	_, e := s.w.Write(s.aead.Seal(nil, nonce(s.prefix, s.n, last), s.buf[:size], nil))
	s.n++
	s.buf = append(s.buf[:0], s.buf[size:]...)
	return e
}
func (s *sealWriter) Write(p []byte) (int, error) {
	if s.closed {
		return 0, errors.New("closed")
	}
	total := len(p)
	for len(p) > 0 {
		// Keep one full chunk back: only Close knows which one is the last.
		if len(s.buf) == chunkSize {
			if e := s.flush(false); e != nil {
				return total - len(p), e
			}
		}
		n := min(chunkSize-len(s.buf), len(p))
		s.buf = append(s.buf, p[:n]...)
		p = p[n:]
	}
	return total, nil
}
func (s *sealWriter) Close() error {
	if s.closed {
		return nil
	}
	s.closed = true
	return s.flush(true)
}

type sealReader struct {
	r      *bufio.Reader
	aead   cipher.AEAD
	prefix []byte
	plain  []byte
	n      uint32
	done   bool
}

// SealedReader decrypts a file made by SealWriter. It returns io.EOF only after
// the marked last chunk; anything else is ErrSealed.
func (v *Vault) SealedReader(r io.Reader) (io.Reader, string, error) {
	b := bufio.NewReaderSize(r, chunkSize+64)
	take := func(n int) []byte {
		out := make([]byte, n)
		if _, e := io.ReadFull(b, out); e != nil {
			return nil
		}
		return out
	}
	if string(take(len(sealedMagic))) != sealedMagic {
		return nil, "", ErrSealed
	}
	field := func() []byte {
		size := take(1)
		if size == nil {
			return nil
		}
		return take(int(size[0]))
	}
	id, sealed, prefix := field(), field(), take(prefixSize)
	if id == nil || sealed == nil || prefix == nil {
		return nil, "", ErrSealed
	}
	key, e := v.Open("file:"+string(id), sealed)
	if e != nil {
		return nil, "", ErrSealed
	}
	aead, e := newGCM(key)
	if e != nil {
		return nil, "", ErrSealed
	}
	return &sealReader{r: b, aead: aead, prefix: prefix}, string(id), nil
}

func (s *sealReader) Read(p []byte) (int, error) {
	for len(s.plain) == 0 {
		if s.done {
			return 0, io.EOF
		}
		chunk := make([]byte, chunkSize+s.aead.Overhead())
		n, e := io.ReadFull(s.r, chunk)
		if e != nil && !errors.Is(e, io.ErrUnexpectedEOF) {
			return 0, ErrSealed
		}
		_, more := s.r.Peek(1)
		last := more != nil
		if s.plain, e = s.aead.Open(chunk[:0], nonce(s.prefix, s.n, last), chunk[:n], nil); e != nil {
			return 0, ErrSealed
		}
		s.n++
		s.done = last
	}
	n := copy(p, s.plain)
	s.plain = s.plain[n:]
	return n, nil
}

// NeedsPrevious tells whether a sealed file opens, and only with the key before
// the present one.
func (v *Vault) NeedsPrevious(r io.ReadSeeker) bool {
	if v.old == nil {
		return false
	}
	if _, _, e := v.old.SealedReader(r); e != nil {
		return false
	}
	_, e := r.Seek(0, io.SeekStart)
	return e == nil
}
