package config

import (
	"errors"
	"net/netip"
	"net/url"
	"strings"
)

// normalizeDictation checks dictation.server, dictation.server_model and dictation.command. The server's key is never a
// setting: it lives in smithy's auth store (dictation).
func normalizeDictation(key, value string) (string, error) {
	v := strings.TrimSpace(value)
	if len(v) > 2000 || strings.ContainsAny(v, "\r\n\x00") {
		return "", errors.New(key + " must be one line of at most 2000 characters")
	}
	switch {
	case v == "", key == "dictation.server_model":
		return v, nil
	case key == "dictation.command":
		if !strings.Contains(v, "{file}") {
			return "", errors.New("the command must have {file} where the program takes the sound file")
		}
		return v, nil
	case key != "dictation.server":
		return "", errors.New("no such setting: " + key)
	}
	// People copy the whole address of a call, too.
	v = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(v, "/"), "/audio/transcriptions"), "/")
	u, err := url.Parse(v)
	switch {
	case err != nil || u.Hostname() == "" || u.Scheme != "https" && u.Scheme != "http":
		return "", errors.New("the address must begin with http:// or https://, such as http://127.0.0.1:8080/v1")
	case u.User != nil || u.RawQuery != "" || u.ForceQuery || strings.Contains(v, "#"):
		return "", errors.New("the address takes no user, ?query or #fragment: a key in it would show. Store the key by itself")
	case u.Scheme == "http" && !Nearby(u.Hostname()):
		return "", errors.New("plain http only for this machine, your own network and your tailnet: use https for " + u.Hostname())
	}
	return v, nil
}

var tailnet = netip.MustParsePrefix("100.64.0.0/10")

// NearbyIP reports an address of this machine, a private network or a tailnet (whose IPv6 is private already).
func NearbyIP(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || tailnet.Contains(ip)
}

// Nearby reports a host that can be on this machine, a private network or a tailnet. A name only looks like it: who
// connects checks the address it leads to with NearbyIP.
func Nearby(host string) bool {
	if ip, err := netip.ParseAddr(host); err == nil {
		return NearbyIP(ip)
	}
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	if !strings.Contains(host, ".") {
		return true
	}
	for _, end := range []string{".localhost", ".local", ".lan", ".internal", ".home.arpa", ".ts.net"} {
		if strings.HasSuffix(host, end) {
			return true
		}
	}
	return false
}
