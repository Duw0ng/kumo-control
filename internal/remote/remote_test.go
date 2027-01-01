package remote

import (
	"strings"
	"testing"
)

func TestMetrics(t *testing.T) {
	m := parseMetrics("@hostname\nnode\n@os\nPRETTY_NAME=\"Debian\"\n@cpu1\ncpu 10 0 10 80 0 0 0 0 5\n@cpu2\ncpu 20 0 20 160 0 0 0 0 10\n@mem\nMemTotal: 100 kB\nMemAvailable: 40 kB\n@disk\nFilesystem 1024-blocks Used Available Capacity Mounted on\n/dev/sda 100 40 60 40% /\n")
	if m.CPU == nil || *m.CPU < 19.99 || *m.CPU > 20.01 || m.Memory == nil || m.Memory.Used != 61440 || m.Disk == nil || m.Disk.Used != 40960 || m.OS != "Debian" {
		t.Fatalf("bad metrics: %+v", m)
	}
	unknown := parseMetrics("")
	if unknown.CPU != nil || unknown.Memory != nil || unknown.Disk != nil {
		t.Fatal("unknown metrics represented as zero")
	}
}
func TestDockerGuards(t *testing.T) {
	if !ValidContainerID(strings.Repeat("a", 64)) || ValidContainerID("../bad") || validAction("delete") {
		t.Fatal("operation validation")
	}
	b := append([]byte{1, 0, 0, 0, 0, 0, 0, 3}, []byte("hey")...)
	s, e := demux(b, false)
	if e != nil || s != "hey" {
		t.Fatal(s, e)
	}
	if _, e = demux([]byte{1}, false); e == nil {
		t.Fatal("accepted partial frame")
	}
}
