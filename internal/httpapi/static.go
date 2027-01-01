package httpapi

import (
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/Duw0ng/kumo-control/internal/security"
)

// Static serves the built frontend without directory listings. Vite puts a
// content hash in every file under /assets, so those can be cached forever;
// index.html must always be revalidated to pick up new releases.
func Static(root string) http.Handler {
	files := http.Dir(root)
	server := http.FileServer(files)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		name := path.Clean("/" + r.URL.Path)
		if name != "/" && !isFile(files, name) {
			http.NotFound(w, r)
			return
		}
		if name == "/" {
			serveIndex(w, r, root)
			return
		}
		if strings.HasPrefix(name, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		server.ServeHTTP(w, r)
	})
}

// serveIndex sends the page with a fresh style nonce. The terminal library
// creates <style> elements at runtime; a nonce allows only those, instead of
// opening the policy to every inline style. Scripts stay limited to files.
func serveIndex(w http.ResponseWriter, r *http.Request, root string) {
	page, e := os.ReadFile(filepath.Join(root, "index.html"))
	if e != nil {
		http.NotFound(w, r)
		return
	}
	nonce, e := security.RandomID()
	if e != nil {
		http.Error(w, "Unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Security-Policy", ContentPolicy(nonce))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	meta := `<meta name="kumo-style-nonce" content="` + nonce + `"></head>`
	io.WriteString(w, strings.Replace(string(page), "</head>", meta, 1))
}

// ContentPolicy is the site-wide CSP. An empty nonce allows no inline styles.
func ContentPolicy(nonce string) string {
	style := "'self'"
	if nonce != "" {
		style += " 'nonce-" + nonce + "'"
	}
	return "default-src 'self'; script-src 'self'; style-src " + style + "; img-src 'self' data:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; form-action 'self'; base-uri 'none'"
}

func isFile(files http.FileSystem, name string) bool {
	f, e := files.Open(name)
	if e != nil {
		return false
	}
	defer f.Close()
	var info os.FileInfo
	info, e = f.Stat()
	return e == nil && info.Mode().IsRegular()
}
