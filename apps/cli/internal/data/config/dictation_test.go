package config

import "testing"

func TestDictationOfOnesOwn(t *testing.T) {
	for _, c := range [][3]string{
		{"dictation.server", " http://127.0.0.1:8080/v1/ ", "http://127.0.0.1:8080/v1"},
		{"dictation.server", "https://api.openai.com/v1/audio/transcriptions", "https://api.openai.com/v1"},
		{"dictation.server", "http://nas:8000/v1", "http://nas:8000/v1"},
		{"dictation.server", "http://box.tail1.ts.net/v1", "http://box.tail1.ts.net/v1"},
		{"dictation.server", "http://192.168.1.4:9000", "http://192.168.1.4:9000"},
		{"dictation.server", "http://100.64.0.9/v1", "http://100.64.0.9/v1"},
		{"dictation.server", "http://[fd7a:115c:a1e0::2]:80/v1", "http://[fd7a:115c:a1e0::2]:80/v1"},
		{"dictation.server", "", ""},
		{"dictation.server_model", " whisper-1 ", "whisper-1"},
		{"dictation.command", " say-it --in={file} ", "say-it --in={file}"},
	} {
		if got, _, err := Normalize(c[0], c[1]); err != nil || got != c[2] {
			t.Errorf("%s %q = %q %v", c[0], c[1], got, err)
		}
	}
	for _, c := range [][2]string{
		{"dictation.server", "http://api.openai.com/v1"},
		{"dictation.server", "http://8.8.8.8/v1"},
		{"dictation.server", "http://100.128.0.1/v1"},
		{"dictation.server", "api.openai.com/v1"},
		{"dictation.server", "file:///etc/passwd"},
		{"dictation.server", "https://me:secret@speech.example/v1"},
		{"dictation.server", "https://speech.example/v1?key=secret"},
		{"dictation.server", "https://speech.example/v1#x"},
		{"dictation.command", "whisper-cli -nt"},
		{"dictation.command", "whisper-cli {file}\nrm x"},
		{"dictation.server_key", "secret"},
	} {
		if got, _, err := Normalize(c[0], c[1]); err == nil {
			t.Errorf("%s %q taken as %q", c[0], c[1], got)
		}
	}
	// They say where the sound and a key go and what program runs: no repo and no paired device picks that.
	for _, k := range []string{"dictation", "dictation.server", "dictation.server_model", "dictation.command"} {
		if !OwnerOnly(k) || k != "dictation" && !UserOnly(k) {
			t.Errorf("%s is not the owner's alone", k)
		}
	}
	if OwnerOnly("dictation.language") {
		t.Error("a paired phone cannot choose the language")
	}
}
