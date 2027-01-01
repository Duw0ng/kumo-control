package remote

import (
	"strings"
	"testing"
)

func TestPortRangesPreserveBindings(t *testing.T) {
	raw := []rawPort{}
	for port := 25500; port <= 25600; port++ {
		raw = append(raw, rawPort{IP: "0.0.0.0", PrivatePort: port, PublicPort: port, Type: "tcp"}, rawPort{IP: "::", PrivatePort: port, PublicPort: port, Type: "tcp"}, rawPort{IP: "::", PrivatePort: port, PublicPort: port, Type: "tcp"})
	}
	raw = append(raw, rawPort{IP: "127.0.0.1", PrivatePort: 5432, PublicPort: 5432, Type: "tcp"}, rawPort{PrivatePort: 8080, Type: "tcp"})
	ranges := groupPorts(raw)
	if len(ranges) != 3 {
		t.Fatalf("expected 3 ranges: %+v", ranges)
	}
	if ranges[1].AllInterfaces || ranges[1].Addresses[0] != "127.0.0.1" {
		t.Fatal("loopback misclassified")
	}
	if ranges[2].PublicStart != 0 {
		t.Fatal("container-only port must be last and unpublished")
	}
	r := ranges[0]
	if !r.AllInterfaces || r.PublicStart != 25500 || r.PublicEnd != 25600 || len(r.Addresses) != 2 {
		t.Fatalf("bad range: %+v", r)
	}
	if !strings.Contains(legacyPorts(ranges)[0], "25500-25600") {
		t.Fatal("range label lost")
	}
}
func TestPortRangesDoNotMergeDifferentBindingsOrMappings(t *testing.T) {
	ranges := groupPorts([]rawPort{
		{IP: "0.0.0.0", PrivatePort: 80, PublicPort: 8080, Type: "tcp"},
		{IP: "127.0.0.1", PrivatePort: 81, PublicPort: 8081, Type: "tcp"},
		{IP: "127.0.0.1", PrivatePort: 82, PublicPort: 9090, Type: "tcp"},
		{IP: "127.0.0.1", PrivatePort: 83, PublicPort: 9091, Type: "udp"},
	})
	if len(ranges) != 4 {
		t.Fatalf("unsafe merge: %+v", ranges)
	}
}
