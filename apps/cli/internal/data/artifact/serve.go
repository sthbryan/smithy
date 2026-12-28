package artifact

import (
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

var hostForm = regexp.MustCompile(`^[A-Za-z0-9.-]+(:[0-9]+)?$`)

// CSP is the policy of artifact id on host. sandbox without allow-same-origin gives the page an origin
// of its own, so it never reads what the web app keeps; its only address on the daemon is its own
// folder, so it cannot ask the API anything, also where a proxy signs the person in on every request.
func CSP(host, id string) string {
	own := "'none'"
	from := "https:"
	if hostForm.MatchString(host) {
		own = host + Path(id)
		from = own + " https:"
	}
	return "sandbox allow-scripts allow-forms allow-modals allow-downloads allow-popups allow-popups-to-escape-sandbox; " +
		"default-src 'none'; script-src 'unsafe-inline' 'unsafe-eval' blob: " + from + "; style-src 'unsafe-inline' " + from +
		"; img-src data: blob: " + from + "; font-src data: " + from + "; media-src data: blob: " + from +
		"; worker-src blob:; connect-src " + own + "; form-action 'none'; base-uri 'none'"
}

// Serve answers /a/<id>/<file>. The id is the only key: it is random and unguessable. Off, a missing
// artifact and a missing file look the same.
func Serve(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	id, file, slash := strings.Cut(strings.TrimPrefix(r.URL.Path, "/a/"), "/")
	h.Set("Content-Security-Policy", CSP(r.Host, id))
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !Enabled() || !idForm.MatchString(id) {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(filepath.Join(Dir(), id, filesDir))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer root.Close()
	if !slash {
		http.Redirect(w, r, Path(id), http.StatusFound) //nolint:gosec // id matched idForm: a path here
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+file), "/")
	if name == "" || strings.HasSuffix(file, "/") {
		name = path.Join(name, index)
	}
	f, err := root.Open(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	ct := types[strings.ToLower(path.Ext(name))]
	if err != nil || !st.Mode().IsRegular() || ct == "" {
		http.NotFound(w, r)
		return
	}
	h.Set("Content-Type", ct)
	h.Set("Access-Control-Allow-Origin", "*")
	http.ServeContent(w, r, "", st.ModTime(), f)
}
