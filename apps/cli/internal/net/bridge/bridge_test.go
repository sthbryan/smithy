package bridge

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestHelperBridge is the fake host side: a banner, the Magic line, then stdio to BRIDGE_ADDR.
func TestHelperBridge(t *testing.T) {
	addr := os.Getenv("BRIDGE_ADDR")
	if addr == "" {
		t.Skip("helper")
	}
	if os.Getenv("BRIDGE_ARGS") != "" {
		_ = os.WriteFile(os.Getenv("BRIDGE_ARGS"), []byte(os.Getenv("BRIDGE_SEEN")), 0o600)
	}
	fmt.Println("Welcome to box\nlast login: never")
	fmt.Println(Magic)
	c, err := net.Dial("tcp", addr)
	if err != nil {
		os.Exit(3)
	}
	go func() { _, _ = io.Copy(c, os.Stdin); _ = c.(*net.TCPConn).CloseWrite() }()
	_, _ = io.Copy(os.Stdout, c)
	os.Exit(0)
}

// FakeSSH points SMITHY_SSH at a script that runs this test binary as the host's smithy bridge,
// and returns the file the ssh arguments land in.
func fakeSSH(t *testing.T, addr string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	dir := t.TempDir()
	exe, _ := os.Executable()
	args := filepath.Join(dir, "args")
	script := fmt.Sprintf("#!/bin/sh\nBRIDGE_SEEN=\"$*\" BRIDGE_ARGS=%q BRIDGE_ADDR=%q exec %q -test.run='^TestHelperBridge$'\n", args, addr, exe)
	p := filepath.Join(dir, "ssh")
	if err := os.WriteFile(p, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SMITHY_SSH", p)
	return args
}

func TestParse(t *testing.T) {
	for raw, want := range map[string]string{
		"ssh://box":             "ssh://box",
		"ssh://me@box.lan:2222": "ssh://me@box.lan:2222",
		"ssh://me@box/":         "ssh://me@box",
		"ssh://[::1]:22":        "ssh://[::1]:22",
	} {
		got, err := Parse(raw)
		if err != nil || got.String() != want {
			t.Errorf("Parse(%q) = %v, %v; want %s", raw, got, err, want)
		}
	}
	for _, raw := range []string{"ssh://-oProxyCommand=touch%20x", "ssh://-oProxyCommand=x@box", "ssh://me:pw@box", "ssh://box/path", "ssh://box?x=1", "http://box", "ssh://", "ssh://box:0", "ssh://b%20ox"} {
		if _, err := Parse(raw); err == nil {
			t.Errorf("Parse(%q) accepted", raw)
		}
	}
}

func TestArgsEndOptionsBeforeHost(t *testing.T) {
	tg, _ := Parse("ssh://me@box:2222")
	a := tg.Args(true, "smithy", "bridge")
	i := slices.Index(a, "--")
	if i < 0 || a[i+1] != "box" || !slices.Contains(a, "BatchMode=yes") || !slices.Contains(a, "2222") || !slices.Contains(a, "me") {
		t.Fatalf("args %v", a)
	}
	if slices.Contains(tg.Args(false), "BatchMode=yes") {
		t.Fatal("interactive run must let ssh ask")
	}
}

func TestSkipToMagic(t *testing.T) {
	r := bufio.NewReader(strings.NewReader("motd\r\n" + Magic + "\r\nHTTP"))
	if err := SkipToMagic(r); err != nil {
		t.Fatal(err)
	}
	if rest, _ := io.ReadAll(r); string(rest) != "HTTP" {
		t.Fatalf("rest %q", rest)
	}
	if err := SkipToMagic(bufio.NewReader(strings.NewReader("no magic\n"))); err == nil {
		t.Fatal("no magic accepted")
	}
}

func TestHTTPThroughBridge(t *testing.T) {
	var host string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host = r.Host
		fmt.Fprint(w, "hello "+r.URL.Path)
	}))
	defer srv.Close()
	args := fakeSSH(t, srv.Listener.Addr().String())
	tg, _ := Parse("ssh://me@box")
	res, err := HTTPClient(tg, 10*time.Second).Get(Base + "/v1/hello")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(res.Body)
	res.Body.Close()
	if string(b) != "hello /v1/hello" || host != "localhost" {
		t.Fatalf("got %q host %q", b, host)
	}
	seen, _ := os.ReadFile(args)
	if !strings.HasSuffix(string(seen), "-- box smithy bridge") || !strings.Contains(string(seen), "BatchMode=yes") {
		t.Fatalf("ssh args %q", seen)
	}
}

func TestDialFailureSaysWhy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script")
	}
	p := filepath.Join(t.TempDir(), "ssh")
	t.Setenv("SMITHY_SSH", p)
	tg, _ := Parse("ssh://box")
	for script, want := range map[string]string{
		"echo 'sh: smithy: command not found' >&2\nexit 127":  "smithy not found on the host",
		"echo 'Permission denied (publickey).' >&2\nexit 255": "Permission denied",
	} {
		_ = os.WriteFile(p, []byte("#!/bin/sh\n"+script+"\n"), 0o700)
		if _, err := Dial(context.Background(), tg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err %v, want %q", err, want)
		}
	}
}

// TestCloseEndsSSH: the daemon's side sees the connection end, so no ssh process stays behind.
func TestCloseEndsSSH(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got, ended := make(chan struct{}), make(chan struct{})
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_, _ = io.ReadFull(c, make([]byte, 1))
		close(got)
		_, _ = io.Copy(io.Discard, c)
		close(ended)
	}()
	wait := func(c chan struct{}, why string) {
		t.Helper()
		select {
		case <-c:
		case <-time.After(10 * time.Second):
			t.Fatal(why)
		}
	}
	fakeSSH(t, ln.Addr().String())
	tg, _ := Parse("ssh://box")
	c, err := Dial(context.Background(), tg)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	wait(got, "nothing came through") // ssh is connected: closing before that ends it with no connection to see
	c.Close()
	c.Close() // a second one is harmless
	wait(ended, "ssh still runs after Close")
}
