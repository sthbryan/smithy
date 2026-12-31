package dictation

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Hex 4: `hex --transcribe-wav FILE --model FILE [--lang CODE]` writes "transcript: …" and a line "meta: …". Called that
// way it neither pastes nor keeps the words. It loads its model each time, about a second in all; its control socket
// takes no sound, so asking the open app is no way around that. Without --model it takes one that only knows English,
// whatever the person chose in the app, so smithy says which.

// model4 is a model of Hex 4 by how its file name begins.
type model4 struct {
	file    string
	all     bool // it knows Languages, not only English
	detects bool // it hears by itself which one it is
}

// models4 are the ones of its catalog that know any of Languages; the first that is here is taken when the person's own
// choice does not know the language.
var models4 = []model4{
	{"parakeet-tdt-0.6b-v3", true, true},
	{"parakeet-ultra", true, true},
	{"orukeet", true, true},
	{"fluid-speech-pro", true, true},
	{"cohere-transcribe-2.0", true, true}, // and its nano
	{"qwen3-asr", true, true},
	{"whisper-large-v3-turbo", true, true},
	{"nemotron-3.5-asr", true, true},
	{"granite-speech-5.0", true, true},
	{"cohere-transcribe-03-2026", true, false},
	{"tinyasr-en-es-it-pt", true, false},
	{"parakeet-unified-en", false, false},
	{"parakeet-tdt-0.6b-v2", false, false},
	{"underdog-bark", false, false},
}

// known4 is what smithy knows of the model in file. One that is not in the catalog is the person's own: it is taken at its word.
func known4(file string) (m model4, listed bool) {
	name := strings.ToLower(filepath.Base(file))
	for _, m := range models4 {
		if strings.HasPrefix(name, m.file) {
			return m, true
		}
	}
	return model4{name, true, true}, false
}

// choose4 is the model and the language to ask Hex 4 for, no file when none that is here knows it: the one the person picked in Hex
// if it can, else the first of models4.
func choose4(picked string, files []string, lang string, likely []string) (file, code string) {
	english := lang == "en" || lang == Auto && slices.Equal(likely, []string{"en"})
	can := func(m model4) (string, bool) {
		switch {
		case !m.all:
			return "en", english
		case lang != Auto || m.detects:
			return lang, true
		case len(likely) > 0:
			return likely[0], true
		}
		return "", false
	}
	if picked != "" {
		m, _ := known4(picked)
		if code, ok := can(m); ok {
			return picked, code
		}
	}
	for _, m := range models4 {
		for _, f := range files {
			if is, listed := known4(f); listed && is == m {
				if code, ok := can(m); ok {
					return f, code
				}
			}
		}
	}
	return "", ""
}

func hexData(goos, home string) string {
	if d := os.Getenv("HEX_APPLICATION_SUPPORT_DIR"); d != "" {
		return d
	}
	switch goos {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "hex")
	case "windows":
		return filepath.Join(os.Getenv("LOCALAPPDATA"), "hex")
	}
	if d := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(d) {
		return filepath.Join(d, "hex")
	}
	return filepath.Join(home, ".local", "share", "hex")
}

func hexHomes(home string) []string {
	if d := os.Getenv("BLOOD_HEX_HOME"); d != "" {
		return []string{d}
	}
	return []string{filepath.Join(home, ".blood-hex"), filepath.Join(home, ".blood-hex-dev")}
}

// files are the speech models Hex has here.
func (h hex) files() (out []string) {
	for _, d := range append([]string{h.data}, h.homes...) {
		all, _ := os.ReadDir(filepath.Join(d, "models"))
		for _, e := range all {
			n := strings.ToLower(e.Name())
			helper := strings.HasPrefix(n, "silero") || strings.HasPrefix(n, "vad-") || strings.HasPrefix(n, "smart-turn")
			model := strings.HasSuffix(n, ".gguf") || strings.HasSuffix(n, ".tzf") || strings.HasSuffix(n, ".tzf.gz") || strings.HasSuffix(n, ".bin")
			if model && !helper {
				out = append(out, filepath.Join(d, "models", e.Name()))
			}
		}
	}
	return out
}

// picked is the model the person chose in the app, "" when it does not say. Asking makes Hex create its settings, so it
// is asked only where it has some.
func (h hex) picked() string {
	if !slices.ContainsFunc(h.homes, func(d string) bool {
		_, err := os.Stat(filepath.Join(d, "history.sqlite"))
		return err == nil
	}) {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second) // it waits while the app writes there
	defer cancel()
	out, _, _ := command(ctx, h.bin, "--setting", "model_path")
	p, ok := strings.CutPrefix(strings.TrimSpace(string(out)), "model_path=")
	if _, err := os.Stat(p); !ok || err != nil {
		return "" // "(unset)", or a file that is gone
	}
	return p
}

func (h hex) hear4(ctx context.Context, wav, lang string, likely []string) (string, error) {
	model, code := choose4(h.picked(), h.files(), lang, likely)
	if model == "" {
		return "", errCannot
	}
	args := []string{"--transcribe-wav", wav, "--model", model}
	if code != Auto {
		args = append(args, "--lang", code)
	}
	stdout, stderr, err := command(ctx, h.bin, args...)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	if err != nil {
		return "", lastWords(stderr, err)
	}
	_, said, ok := bytes.Cut(append([]byte("\n"), stdout...), []byte("\ntranscript:"))
	if !ok {
		return "", errors.New("its answer was not one Smithy knows")
	}
	if i := bytes.LastIndex(said, []byte("\nmeta:")); i >= 0 {
		said = said[:i]
	}
	return strings.TrimSpace(string(said)), nil
}
