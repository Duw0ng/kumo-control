package backup

import (
	"os"
	"path/filepath"

	"github.com/Duw0ng/kumo-control/internal/security"
)

// Sealed counts the copies in a folder that only the previous master key opens.
func Sealed(dir string, v *security.Vault) (n int) {
	if dir == "" {
		return 0
	}
	files, _ := filepath.Glob(filepath.Join(dir, "*.kumobak"))
	files = append(append(files, SelfCopies(dir, SelfOwn)...), SelfCopies(dir, SelfHome)...)
	for _, name := range files {
		f, e := os.Open(name)
		if e != nil {
			continue
		}
		if v.NeedsPrevious(f) {
			n++
		}
		f.Close()
	}
	return n
}
