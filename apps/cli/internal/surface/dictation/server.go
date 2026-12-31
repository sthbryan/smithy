package dictation

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/netip"
	"net/textproto"
	"net/url"
	"strings"
	"syscall"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// Remote is a speech server of the form OpenAI's has: POST {URL}/audio/transcriptions. Many programs that one runs
// oneself speak it too. URL is checked by config (dictation.server); Key is "" for a server that wants none.
type Remote struct{ URL, Model, Key string }

// Where a server of the person's own is, for Goes.
const (
	Here    = "here"
	Network = "network"
)

// Host is the server as people know it: its name, and its port when it has one of its own.
func (r Remote) Host() string {
	if u, err := url.Parse(r.URL); err == nil {
		return u.Host
	}
	return ""
}

// Goes is where the sound goes: Here, Network, or the name of the host. A name under https is taken for somewhere else,
// for only http is kept to addresses that are near.
func (r Remote) Goes() string {
	u, err := url.Parse(r.URL)
	if err != nil || r.URL == "" {
		return ""
	}
	host := u.Hostname()
	ip, err := netip.ParseAddr(host)
	switch {
	case config.Loopback(host):
		return Here
	case u.Scheme == "http", err == nil && config.NearbyIP(ip):
		return Network
	}
	return u.Host
}

var (
	errFar      = errors.New("over http it may only be on this computer, your own network or your tailnet, and that name leads elsewhere. Use https")
	errStranger = errors.New("there is no speech server of the kind OpenAI's is at that address. Many need /v1 at its end")
)

// client goes to r alone: no redirect is followed, for the sound and the key would go along, and what Goes calls near
// is, whatever its name leads to.
func (r Remote) client() *http.Client {
	t := &http.Transport{Proxy: http.ProxyFromEnvironment, DisableKeepAlives: true, ForceAttemptHTTP2: true, TLSHandshakeTimeout: 10 * time.Second}
	d := &net.Dialer{Timeout: 10 * time.Second}
	if to := r.Goes(); to == Here || to == Network {
		t.Proxy = nil
		d.Control = func(_, addr string, _ syscall.RawConn) error {
			if a, err := netip.ParseAddrPort(addr); err != nil || !config.NearbyIP(a.Addr()) {
				return errFar
			}
			return nil
		}
	}
	t.DialContext = d.DialContext
	return &http.Client{Transport: t, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// ask sends req and gives the answer when it is one, else why not in words for people.
func (r Remote) ask(req *http.Request) ([]byte, error) {
	if r.Key != "" {
		req.Header.Set("Authorization", "Bearer "+r.Key)
	}
	res, err := r.client().Do(req) //nolint:gosec // the address is the owner's own setting, checked by Nearby and at the dial
	var bad *tls.CertificateVerificationError
	switch {
	case req.Context().Err() != nil:
		return nil, req.Context().Err()
	case errors.Is(err, errFar):
		return nil, errFar
	case errors.As(err, &bad):
		return nil, errors.New("the computer where Smithy runs does not trust its https certificate")
	case err != nil:
		return nil, errors.New("it does not answer. Check that it is on, and the address")
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxAnswer+1))
	switch {
	case req.Context().Err() != nil:
		return nil, req.Context().Err()
	case err != nil:
		return nil, errors.New("it broke off in the middle of its answer")
	case len(b) > maxAnswer:
		return nil, errTooLong
	case res.StatusCode == http.StatusOK:
		return b, nil
	}
	return nil, r.refusal(res, b)
}

func (r Remote) refusal(res *http.Response, body []byte) error {
	code := res.StatusCode
	why, id := reason(body)
	if r.Key != "" {
		why = strings.ReplaceAll(why, r.Key, "[key]")
	}
	low := strings.ToLower(why)
	switch {
	case code >= 300 && code < 400:
		to := "another address"
		if u, err := res.Location(); err == nil && u.Host != "" {
			to = u.Scheme + "://" + u.Host
		}
		return errors.New("it sends on to " + to + ". Smithy does not follow, for your voice and your key would go there. If that is right, give that address")
	case code == http.StatusUnauthorized && r.Key == "":
		return errors.New("it wants a key")
	case code == http.StatusUnauthorized:
		return errors.New("it does not take the key")
	case r.Model != "" && (id == "model_not_found" || code == http.StatusNotFound && strings.Contains(low, "model")):
		return fmt.Errorf("it does not know the model %s", r.Model)
	case code == http.StatusNotFound, code == http.StatusMethodNotAllowed:
		return errStranger
	case why != "":
		return errors.New(text.Cut(why, 200))
	}
	return fmt.Errorf("it answered %d %s", code, http.StatusText(code))
}

// reason is what a server says went wrong, and its name for it: {"error":{"message","code"}} as OpenAI's, or a plain
// "error", "message" or "detail".
func reason(body []byte) (why, id string) {
	var a struct{ Error, Detail, Message json.RawMessage }
	if json.Unmarshal(body, &a) != nil {
		return "", ""
	}
	for _, raw := range []json.RawMessage{a.Error, a.Detail, a.Message} {
		var s string
		var o struct {
			Message, Msg string
			Code         any
		}
		var l []struct{ Msg string }
		switch {
		case len(raw) == 0:
			continue
		case json.Unmarshal(raw, &s) == nil:
		case json.Unmarshal(raw, &l) == nil && len(l) > 0:
			s = l[0].Msg
		case json.Unmarshal(raw, &o) == nil:
			s = o.Message + o.Msg
			id, _ = o.Code.(string)
		}
		if s = text.Clean(s); s != "" {
			return s, id
		}
	}
	return "", ""
}

func (r Remote) hear(ctx context.Context, s Sound, lang string, _ []string) (string, error) {
	var b bytes.Buffer
	w := multipart.NewWriter(&b) // writing to memory does not fail
	f, _ := w.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="file"; filename="sound.wav"`}, "Content-Type": {"audio/wav"}})
	_, _ = f.Write(s.wav())
	_ = w.WriteField("response_format", "json")
	if r.Model != "" {
		_ = w.WriteField("model", r.Model)
	}
	if lang != Auto {
		_ = w.WriteField("language", lang)
	}
	_ = w.Close()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.URL+"/audio/transcriptions", &b)
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	said, err := r.ask(req)
	if err != nil {
		return "", err
	}
	var a struct{ Text *string }
	if json.Unmarshal(said, &a) == nil && a.Text != nil {
		return spokenOnly(*a.Text), nil
	}
	if why, _ := reason(said); why != "" { // some say so with 200
		return "", errors.New(text.Cut(why, 200))
	}
	return "", errStranger
}

// Models are the ones the server says it has. Not every server says: then the person writes the name.
func (r Remote) Models(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.URL+"/models", nil)
	if err != nil {
		return nil, err
	}
	b, err := r.ask(req)
	if err != nil && !errors.Is(err, errStranger) {
		return nil, err
	}
	var l struct{ Data []struct{ ID string } }
	_ = json.Unmarshal(b, &l)
	out := []string{}
	for _, m := range l.Data {
		if id := text.Clean(m.ID); id != "" && len(id) <= 200 && len(out) < 500 {
			out = append(out, id)
		}
	}
	return out, nil
}
