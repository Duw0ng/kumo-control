package remote

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCleanFolders(t *testing.T) {
	got, e := CleanFolders([]string{"/a/b/", "/a", "/ab", "/a/b/c", "/z"})
	if e != nil || !slices.Equal(got, []string{"/a", "/ab", "/z"}) {
		t.Fatal(got, e)
	}
	for _, bad := range [][]string{{}, {"/"}, {"a"}, {"/a/.."}, {"/proc/1"}, {"/sys"}, {"/a\nb"}} {
		if _, e := CleanFolders(bad); !errors.Is(e, ErrFolders) {
			t.Error(bad, e)
		}
	}
}

// folderTar is what Docker sends for /crafty/servers.
func folderTar(t *testing.T) []byte {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range []*tar.Header{
		{Name: "servers/", Typeflag: tar.TypeDir, Mode: 0o750, Uid: 1000},
		{Name: "servers/w/a.mca", Typeflag: tar.TypeReg, Mode: 0o640, Uid: 1000, Size: 5000},
		{Name: "servers/w/hard", Typeflag: tar.TypeLink, Linkname: "servers/w/a.mca"},
		{Name: "servers/w/soft", Typeflag: tar.TypeSymlink, Linkname: "../x"},
		{Name: "servers/" + strings.Repeat("ñ", 120), Typeflag: tar.TypeReg, Size: 3},
	} {
		if e := w.WriteHeader(h); e != nil {
			t.Fatal(e)
		}
		w.Write(bytes.Repeat([]byte("x"), int(h.Size)))
	}
	w.Close()
	return b.Bytes()
}

func entries(t *testing.T, raw []byte) (out []string) {
	r := tar.NewReader(bytes.NewReader(raw))
	for {
		h, e := r.Next()
		if e == io.EOF {
			return out
		}
		if e != nil {
			t.Fatal(e)
		}
		line := h.Name
		if h.Linkname != "" {
			line += ">" + h.Linkname
		}
		out = append(out, line)
	}
}

func TestRepackAndRelocate(t *testing.T) {
	raw := folderTar(t)
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	n, e := repack(bytes.NewReader(raw), "/crafty/servers", w)
	w.Close()
	if e != nil || n != 2 {
		t.Fatal(n, e)
	}
	got := entries(t, b.Bytes())
	if got[0] != "crafty/servers/" || got[1] != "crafty/servers/w/a.mca" || got[2] != "crafty/servers/w/hard>crafty/servers/w/a.mca" || got[3] != "crafty/servers/w/soft>../x" {
		t.Fatal(got)
	}
	var aside bytes.Buffer
	if e = relocate(bytes.NewReader(b.Bytes()), []string{"/crafty/servers"}, "new", &aside); e != nil {
		t.Fatal(e)
	}
	if got = entries(t, aside.Bytes()); got[0] != "crafty/servers/new/" || got[2] != "crafty/servers/new/w/hard>crafty/servers/new/w/a.mca" {
		t.Fatal(got)
	}
	// Paths that fitted in the old format and no longer do.
	var short, long bytes.Buffer
	w = tar.NewWriter(&short)
	deep := "world/" + strings.Repeat("d", 80)
	w.WriteHeader(&tar.Header{Name: "world/", Typeflag: tar.TypeDir, Format: tar.FormatUSTAR})
	w.WriteHeader(&tar.Header{Name: deep, Typeflag: tar.TypeReg, Format: tar.FormatUSTAR})
	w.WriteHeader(&tar.Header{Name: "world/l", Linkname: deep, Typeflag: tar.TypeLink, Format: tar.FormatUSTAR})
	w.Close()
	if e = relocate(&short, []string{"/world"}, Aside(time.Now()), &long); e != nil || len(entries(t, long.Bytes())) != 3 {
		t.Fatal(e)
	}
	var one bytes.Buffer
	w = tar.NewWriter(&one)
	w.WriteHeader(&tar.Header{Name: "app.conf", Typeflag: tar.TypeReg})
	w.Close()
	if _, e = repack(&one, "/etc/app.conf", tar.NewWriter(io.Discard)); !errors.Is(e, ErrFolders) {
		t.Fatal("a single file accepted", e)
	}
	if e = relocate(bytes.NewReader(b.Bytes()), []string{"/other"}, "new", io.Discard); !errors.Is(e, ErrFolders) {
		t.Fatal(e)
	}
	var same bytes.Buffer
	if e = relocate(bytes.NewReader(b.Bytes()), nil, "", &same); e != nil || len(entries(t, same.Bytes())) != 5 {
		t.Fatal(e)
	}
}

// Docker cuts the stream, or leaves out the closing blocks, when a file
// changed in a way it could not read. That is never a good copy.
func TestRepackNoticesACut(t *testing.T) {
	raw := folderTar(t)
	for name, x := range map[string][]byte{"inside a file": raw[:2000], "without the end": raw[:len(raw)-1024], "between files": raw[:1024], "empty": nil} {
		if _, e := repack(bytes.NewReader(x), "/crafty/servers", tar.NewWriter(io.Discard)); !errors.Is(e, ErrCopyBroken) {
			t.Error(name, e)
		}
	}
	if _, e := repack(bytes.NewReader(raw), "/crafty/other", tar.NewWriter(io.Discard)); !errors.Is(e, ErrCopyBroken) {
		t.Error("another folder accepted", e)
	}
	if a := Aside(time.Unix(0, 0)); a != "kumo-restored-19700101-000000" {
		t.Error(a)
	}
}

// A container that is read-only takes files only inside its own volumes.
func TestEachRoot(t *testing.T) {
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, h := range []*tar.Header{
		{Name: "a/", Typeflag: tar.TypeDir}, {Name: "a/one", Typeflag: tar.TypeReg, Size: 3},
		{Name: "a/hard", Linkname: "a/one", Typeflag: tar.TypeLink}, {Name: "a/soft", Linkname: "../x", Typeflag: tar.TypeSymlink},
		{Name: "ab/c/", Typeflag: tar.TypeDir}, {Name: "ab/c/two", Typeflag: tar.TypeReg, Size: 3},
	} {
		w.WriteHeader(h)
		if h.Size > 0 {
			w.Write([]byte("abc"))
		}
	}
	w.Close()
	roots, got := []string{"/a", "/ab/c", "/empty"}, map[string][]string{}
	put := func(root string, part io.Reader) error {
		raw, e := io.ReadAll(part)
		if e != nil {
			return ErrRestoreHalf
		}
		got[root] = entries(t, raw)
		return nil
	}
	if e := eachRoot(bytes.NewReader(b.Bytes()), roots, put); e != nil {
		t.Fatal(e)
	}
	if !slices.Equal(got["/a"], []string{"./", "./one", "./hard>./one", "./soft>../x"}) || !slices.Equal(got["/ab/c"], []string{"./", "./two"}) || len(got) != 2 {
		t.Fatal(got)
	}
	if e := eachRoot(bytes.NewReader(b.Bytes()), []string{"/a"}, put); !errors.Is(e, ErrFolders) {
		t.Fatal("a file outside the folders accepted", e)
	}
	if e := eachRoot(bytes.NewReader(b.Bytes()[:1025]), roots, put); !errors.Is(e, ErrRestoreHalf) {
		t.Fatal("a cut copy accepted", e)
	}
	refuse := errors.New("refused")
	if e := eachRoot(bytes.NewReader(b.Bytes()), roots, func(string, io.Reader) error { return refuse }); !errors.Is(e, refuse) {
		t.Fatal(e)
	}
}
