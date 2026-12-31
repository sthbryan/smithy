package daemon

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/surface/api"
)

const localPageWait = 1500 * time.Millisecond

var errLeaves = errors.New("it goes on to another site")

// localPage is GET /v1/localpage?url=&from=: a browser does not tell the app why a frame stays empty, so this machine asks
// the page once, when somebody opens it (ADR 0030). Only this machine's own addresses are asked, also after a
// redirect, and only what the state says goes back: never a header or a byte of the page.
func (sv *Server) localPage(w http.ResponseWriter, r *http.Request) {
	if !localOnly(w, r) {
		return
	}
	q := r.URL.Query()
	u, err := url.Parse(q.Get("url"))
	if err != nil || !isLocalPage(u) {
		writeJSON(w, 400, map[string]string{"error": "url must be a page on localhost or 127.0.0.1"})
		return
	}
	writeJSON(w, 200, api.LocalPage{State: lookLocal(r.Context(), u, q.Get("from"))})
}

func isLocalPage(u *url.URL) bool {
	h := strings.ToLower(u.Hostname())
	return (u.Scheme == "http" || u.Scheme == "https") && (h == "localhost" || h == "127.0.0.1") && u.User == nil
}

// lookLocal asks u as a browser would and says how it would end in a frame of from.
func lookLocal(ctx context.Context, u *url.URL, from string) string {
	ctx, stop := context.WithTimeout(ctx, localPageWait)
	defer stop()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil) //nolint:gosec // isLocalPage: this machine only
	if err != nil {
		return "down"
	}
	req.Header.Set("Accept", "text/html,*/*;q=0.8")
	// Not the default transport: a proxy of the environment has no say in this machine's own pages.
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(next *http.Request, via []*http.Request) error {
		if !isLocalPage(next.URL) {
			return errLeaves
		}
		if len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	res, err := c.Do(req) //nolint:gosec // isLocalPage, and CheckRedirect after it
	if err != nil {
		var cert *tls.CertificateVerificationError
		var slow net.Error
		switch {
		case errors.Is(err, errLeaves):
			return "leaves"
		case errors.As(err, &cert):
			return "cert"
		case errors.As(err, &slow) && slow.Timeout():
			return ""
		}
		return "down"
	}
	defer res.Body.Close()
	if refusesFrame(res.Header, res.Request.URL, from) {
		return "refuses"
	}
	return "ok"
}

// refusesFrame reads what a page says about being shown in another one. As in the browsers, frame-ancestors wins over
// X-Frame-Options, and the app is never the page's own origin.
func refusesFrame(h http.Header, page *url.URL, from string) bool {
	said := false
	for _, line := range h.Values("Content-Security-Policy") {
		for _, policy := range strings.Split(line, ",") {
			for _, d := range strings.Split(policy, ";") {
				f := strings.Fields(d)
				if len(f) == 0 || !strings.EqualFold(f[0], "frame-ancestors") {
					continue
				}
				said = true
				if !anyFrames(f[1:], page, from) {
					return true
				}
				break // the first one of a policy counts
			}
		}
	}
	if said {
		return false
	}
	x := strings.ToUpper(strings.TrimSpace(h.Get("X-Frame-Options")))
	return x == "DENY" || x == "SAMEORIGIN"
}

func anyFrames(sources []string, page *url.URL, from string) bool {
	app, err := url.Parse(from)
	if err != nil || app.Host == "" {
		return true // who asks is not known: the browser decides
	}
	for _, s := range sources {
		s = strings.ToLower(s)
		if s == "*" && strings.HasPrefix(app.Scheme, "http") || s == app.Scheme+":" {
			return true
		}
		scheme, host, ok := strings.Cut(s, "://")
		if !ok {
			scheme, host = page.Scheme, s
		}
		host, _, _ = strings.Cut(host, "/")
		if scheme == app.Scheme && (host == app.Host || host == app.Hostname()+":*") {
			return true
		}
	}
	return false
}
