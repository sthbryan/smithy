package auth

import (
	"bytes"
	"os"
	"runtime"
	"testing"
)

func TestFileEncryptedAtRest(t *testing.T) {
	home(t)
	if err := Set("linear", "lin_api_secretabcd"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(File())
	if bytes.Contains(b, []byte("lin_api_secretabcd")) || bytes.Contains(b, []byte("linear")) {
		t.Fatalf("auth.json holds plaintext: %s", b)
	}
	fi, err := os.Stat(KeyFile())
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("key mode %v", fi.Mode().Perm())
	}
	if k := Stored("linear"); k != "lin_api_secretabcd" {
		t.Errorf("Stored = %q", k)
	}
}

func TestPlaintextRefused(t *testing.T) {
	h := home(t)
	os.MkdirAll(h, 0o700)
	if err := os.WriteFile(File(), []byte(`{"linear":{"key":"lin_api_oldkey1234"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Get("linear"); err == nil {
		t.Fatal("read a plaintext auth file")
	}
	if b, _ := os.ReadFile(File()); !bytes.Contains(b, []byte("lin_api_oldkey1234")) {
		t.Fatal("plaintext file was rewritten")
	}
}

func TestWrongKeyRefused(t *testing.T) {
	home(t)
	if err := Set("linear", "lin_api_secretabcd"); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(KeyFile(), bytes.Repeat([]byte{'0'}, 64), 0o600)
	if _, _, err := Get("linear"); err == nil {
		t.Error("decrypted with a wrong key")
	}
}

func TestReadable(t *testing.T) {
	home(t)
	if !Readable() {
		t.Error("no saved keys: want readable")
	}
	if err := Set("linear", "lin_api_x"); err != nil {
		t.Fatal(err)
	}
	if !Readable() {
		t.Error("keys this smithy saved: want readable")
	}
	for s, want := range map[string]bool{"": true, `{"$enc":2,"nonce":"","data":""}`: false, "not json": false} {
		if err := os.WriteFile(File(), []byte(s), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := Readable(); got != want {
			t.Errorf("%q: readable %v, want %v", s, got, want)
		}
	}
}
