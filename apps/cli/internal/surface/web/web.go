// Package web embeds the built web shell (apps/web/, built by Vite into dist) for the daemon to serve
// at /. The build lands in dist/app and is not committed (docs/adr/0011); without it the
// committed dist/placeholder.html is served, so `go build` needs no Node.
package web

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io"
	"io/fs"
	"mime"
	"net"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed all:dist
var dist embed.FS

// CSP allows only the daemon's own origin; inline styles cover the header's per-cell colours. A page open on this
// machine itself may also show the pages served here in a frame (ADR 0030); from another one, localhost is not this machine.
func CSP(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if host != "localhost" && host != "127.0.0.1" {
		return policy
	}
	return policy + "; frame-src 'self' http://localhost:* http://127.0.0.1:* https://localhost:* https://127.0.0.1:*"
}

const policy = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; connect-src 'self'; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// encodings are the variants served in place of a file, in order of preference. The build writes
// name.br next to each compressible file (apps/web/scripts/compress.mjs). An asset is embedded as
// name.br and name.gz alone, 0.5 MB less than with its original, which is unpacked for the rare
// client that takes neither. Beside an original (index.html, sw.js) the gzip variant is compressed on
// first request and kept in memory.
var encodings = []struct{ token, ext string }{{"br", ".br"}, {"gzip", ".gz"}}

// Built reports whether the real web build is embedded rather than the placeholder.
func Built() bool { return built(dist) }

func built(fsys fs.FS) bool {
	_, err := fs.Stat(fsys, "dist/app/index.html")
	return err == nil
}

// Handler serves the web build: hashed assets as immutable, any other path as index.html
// (client routing). Without a build every page is the placeholder.
func Handler() http.Handler { return handler(dist) }

func handler(fsys fs.FS) http.Handler {
	sub, _ := fs.Sub(fsys, "dist/app")
	index := "index.html"
	if !built(fsys) {
		sub, _ = fs.Sub(fsys, "dist")
		index = "placeholder.html"
	}
	var etags, gzips sync.Map
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", CSP(r.Host))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Frame-Options", "DENY")
		// Chromium then runs the app in a process of its own: a page in a frame whose script never ends does not stop it.
		h.Set("Origin-Agent-Cluster", "?1")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			h.Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if strings.HasPrefix(p, "assets/") {
			if !servable(sub, p) {
				gone(w, r, path.Ext(p))
				return
			}
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
			serve(w, r, sub, p, &etags, &gzips)
			return
		}
		h.Set("Cache-Control", "no-cache")
		if p != "" && p != index && !strings.Contains(p, "/") && servable(sub, p) {
			serve(w, r, sub, p, &etags, &gzips)
			return
		}
		serve(w, r, sub, index, &etags, &gzips)
	})
}

// reload is what a page left open over an update runs in place of a script its build had and this one
// does not: the page loads again, as this version. Not twice in a row, should that not help.
const reload = `const k = "smithy.reloaded", t = Date.now();
if (t - (sessionStorage.getItem(k) || 0) > 10000) {
  sessionStorage.setItem(k, t);
  location.reload();
  await new Promise(() => {});
}
throw new Error("This page is from another version of Smithy. Reload it.");
export default null;
`

// gone answers for an asset of another build. That page asks for a part's styles before its script and
// stops when they fail, so they are empty, not missing.
func gone(w http.ResponseWriter, r *http.Request, ext string) {
	body := map[string]string{".js": reload, ".css": "\n"}[ext]
	if body == "" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mime.TypeByExtension(ext))
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Vary", "*") // the page's service worker cannot keep it either
	_, _ = io.WriteString(w, body)
}

// servable reports whether p is a file of the build a client may ask for by name: the
// precompressed variants are only served in place of their original.
func servable(fsys fs.FS, p string) bool {
	for _, e := range encodings {
		if strings.HasSuffix(p, e.ext) {
			return false
		}
	}
	st, err := fs.Stat(fsys, p)
	if err != nil {
		st, err = fs.Stat(fsys, p+".gz")
	}
	return err == nil && !st.IsDir()
}

// serve writes name, or its precompressed variant the client accepts best, with the original's
// Content-Type and an ETag of the bytes sent; ServeContent handles HEAD, Range and If-None-Match.
func serve(w http.ResponseWriter, r *http.Request, fsys fs.FS, name string, etags, gzips *sync.Map) {
	h := w.Header()
	h.Add("Vary", "Accept-Encoding")
	var data []byte
	file := name
	for _, e := range preferred(r.Header.Get("Accept-Encoding")) {
		if e.token == "gzip" {
			if gz := gzipped(fsys, name, gzips); gz != nil {
				data, file = gz, name+e.ext
				h.Set("Content-Encoding", e.token)
				break
			}
			continue
		}
		if _, err := fs.Stat(fsys, name+e.ext); err == nil {
			file = name + e.ext
			h.Set("Content-Encoding", e.token)
			break
		}
	}
	if data == nil {
		var err error
		if file == name {
			data, err = original(fsys, name)
		} else {
			data, err = fs.ReadFile(fsys, file)
		}
		if err != nil {
			http.NotFound(w, r)
			return
		}
	}
	ct := mime.TypeByExtension(path.Ext(name))
	if strings.HasSuffix(name, ".webmanifest") {
		ct = "application/manifest+json"
	}
	if ct != "" {
		h.Set("Content-Type", ct)
	}
	tag, ok := etags.Load(file)
	if !ok {
		sum := sha256.Sum256(data)
		tag, _ = etags.LoadOrStore(file, `"`+hex.EncodeToString(sum[:8])+`"`)
	}
	h.Set("ETag", tag.(string))
	if h.Get("Content-Encoding") != "" && r.Header.Get("Range") == "" {
		h.Set("Content-Length", strconv.Itoa(len(data)))
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(data))
}

// original is name as built, unpacked from name.gz when only that is embedded.
func original(fsys fs.FS, name string) ([]byte, error) {
	b, err := fs.ReadFile(fsys, name)
	if err == nil {
		return b, nil
	}
	f, gerr := fsys.Open(name + ".gz")
	if gerr != nil {
		return nil, err
	}
	defer f.Close()
	zr, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	return io.ReadAll(zr)
}

// gzipped returns the gzip variant of name: the embedded one when the original is not, else one
// compressed once and cached, or nil when name has no brotli variant (the build's mark of a
// compressible file) or gzip would not be smaller.
func gzipped(fsys fs.FS, name string, cache *sync.Map) []byte {
	if _, err := fs.Stat(fsys, name); err != nil {
		b, _ := fs.ReadFile(fsys, name+".gz")
		return b
	}
	if v, ok := cache.Load(name); ok {
		return v.([]byte)
	}
	var out []byte
	if _, err := fs.Stat(fsys, name+".br"); err == nil {
		if raw, err := fs.ReadFile(fsys, name); err == nil {
			var buf bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&buf, gzip.BestCompression)
			if _, err := zw.Write(raw); err == nil && zw.Close() == nil && buf.Len() < len(raw) {
				out = buf.Bytes()
			}
		}
	}
	v, _ := cache.LoadOrStore(name, out)
	return v.([]byte)
}

// preferred lists the encodings the Accept-Encoding header allows, best first: higher q wins,
// ties keep brotli before gzip, q=0 refuses, and * covers encodings not named.
func preferred(accept string) []struct{ token, ext string } {
	q := map[string]float64{}
	for _, part := range strings.Split(accept, ",") {
		tok, params, _ := strings.Cut(part, ";")
		tok = strings.ToLower(strings.TrimSpace(tok))
		v := 1.0
		if k, val, ok := strings.Cut(strings.TrimSpace(params), "="); ok && strings.TrimSpace(k) == "q" {
			if f, err := strconv.ParseFloat(strings.TrimSpace(val), 64); err == nil {
				v = f
			}
		}
		if tok != "" {
			q[tok] = v
		}
	}
	type cand struct {
		token, ext string
		q          float64
	}
	var out []cand
	for _, e := range encodings {
		v, ok := q[e.token]
		if !ok {
			v, ok = q["*"]
		}
		if ok && v > 0 {
			out = append(out, cand{e.token, e.ext, v})
		}
	}
	if len(out) == 2 && out[1].q > out[0].q {
		out[0], out[1] = out[1], out[0]
	}
	res := make([]struct{ token, ext string }, len(out))
	for i, c := range out {
		res[i] = struct{ token, ext string }{c.token, c.ext}
	}
	return res
}
