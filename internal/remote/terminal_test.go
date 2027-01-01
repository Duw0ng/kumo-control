package remote

import (
	"strings"
	"testing"
)

func TestContainerShellRejectsInjection(t *testing.T) {
	for _, id := range []string{"", "web", "$(id)", strings.Repeat("a", 63) + ";", strings.Repeat("a", 64) + " -u 0"} {
		if cmd, e := containerShell(id); e == nil {
			t.Fatalf("accepted %q: %s", id, cmd)
		}
	}
	id := strings.Repeat("a", 64)
	if cmd, e := containerShell(id); e != nil || !strings.HasPrefix(cmd, "docker exec -it "+id+" sh -c ") {
		t.Fatal(cmd, e)
	}
}
