package dictation

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/proc"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// hex is Hex (github.com/anomalyco/hex) by its command line, which works with the app closed too. Version 4 is another
// program under the same name, with its own command line (hex4.go).
type hex struct {
	bin, version string
	data         string   // where Hex keeps its models
	homes        []string // where version 4 keeps its settings, if it was ever opened
}

// hexModel is the model of Hex 3 that knows most European languages, for when the chosen one lacks the language: on an
// English system Hex starts with one that only knows English.
const hexModel = "parakeet_v3"

// findHex is the Hex of this machine, nil without one. SMITHY_HEX names another program, or "off" for none.
func findHex() *found {
	home, _ := os.UserHomeDir()
	h := hex{data: hexData(runtime.GOOS, home), homes: hexHomes(home)}
	switch env := strings.TrimSpace(os.Getenv("SMITHY_HEX")); env {
	case "":
		h.bin, h.version = hexIn(runtime.GOOS, home, "/Applications")
	case "off":
	default:
		h.bin = env
		h.version, _ = askVersion(env)
	}
	if h.bin == "" {
		return nil
	}
	return &found{engine: h, version: h.version, why: h.why()}
}

func (h hex) name() string { return strings.TrimSpace("Hex " + h.version) }

func (h hex) major() string {
	m, _, _ := strings.Cut(h.version, ".")
	return m
}

// why is what keeps this Hex from being asked, "" when nothing does. A version nobody tried here may open its window, or
// paste, when it is called the old way.
func (h hex) why() string {
	switch h.major() {
	case "2", "3":
		return ""
	case "4":
		if len(h.files()) == 0 && h.picked() == "" {
			return "Hex has no speech model yet. Open Hex and download one."
		}
		return ""
	case "":
		return "Smithy cannot tell which version of Hex this is, so it does not use it."
	}
	return "Smithy does not know " + h.name() + " yet, so it does not use it. It knows Hex 3 and 4."
}

var (
	plistVersion = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`)
	saysVersion  = regexp.MustCompile(`^(?:blood-)?hex v?(\d\S*)`)
)

// versions remembers what a program said its version is until the file changes: Settings asks often.
var versions sync.Map

// askVersion is the version of a program that says it is Hex.
func askVersion(bin string) (string, bool) {
	fi, err := os.Stat(bin)
	if err != nil {
		return "", false
	}
	key := fmt.Sprint(bin, fi.ModTime(), fi.Size())
	v, known := versions.Load(key)
	if !known {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		out, _, err := command(ctx, bin, "--version")
		if err != nil {
			return "", false
		}
		v = ""
		if m := saysVersion.FindSubmatch(out); m != nil {
			v = string(m[1])
		}
		versions.Store(key, v)
	}
	return v.(string), v != ""
}

// hexIn is the program and its version, without opening its window.
func hexIn(goos, home, apps string) (bin, version string) {
	if goos == "darwin" {
		for _, d := range []string{apps, filepath.Join(home, "Applications")} {
			c := filepath.Join(d, "Hex.app", "Contents")
			// The Hex from before 2.0 has the same name and no command line: running it would open its window.
			b, err := os.ReadFile(filepath.Join(c, "Info.plist")) // #nosec G304 -- a fixed path
			if err != nil || !bytes.Contains(b, []byte("anomaly.hex")) {
				continue
			}
			if m := plistVersion.FindSubmatch(b); m != nil {
				version = string(m[1])
			}
			return filepath.Join(c, "MacOS", "hex"), version
		}
		return "", ""
	}
	data := filepath.Join(home, ".local", "share", "hex")
	if goos == "windows" {
		data = filepath.Join(os.Getenv("APPDATA"), "hex")
	}
	// Other programs are called hex too: this one has been used here when its data folder is there.
	if fi, err := os.Stat(data); err != nil || !fi.IsDir() {
		return "", ""
	}
	for _, name := range []string{"hex", "blood-hex"} { // version 4 has its own name outside the Mac
		if p, err := exec.LookPath(name); err == nil {
			if v, ok := askVersion(p); ok {
				return p, v
			}
		}
	}
	return "", ""
}

func (h hex) hear(ctx context.Context, s Sound, lang string, likely []string) (string, error) {
	wav, gone, err := s.file()
	if err != nil {
		return "", err
	}
	defer gone()
	if h.major() == "4" {
		return h.hear4(ctx, wav, lang, likely)
	}
	tries := [][]string{{"--language", lang}, {"--model", hexModel, "--language", lang}}
	if lang == Auto && len(likely) > 0 {
		tries = append(tries, []string{"--language", likely[0]}) // a model that cannot tell which language it hears
	}
	for _, args := range tries {
		var out string
		if out, err = h.run(ctx, wav, args); !errors.Is(err, errCannot) {
			return out, err
		}
	}
	return "", err
}

func (h hex) run(ctx context.Context, wav string, args []string) (string, error) {
	// A refusal is an answer too: Hex exits with 1 and says why on stdout.
	stdout, stderr, runErr := command(ctx, h.bin, append([]string{"transcribe", wav, "--json"}, args...)...)
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var r struct{ Status, Text, Code, Message string }
	if err := json.Unmarshal(stdout, &r); err != nil {
		return "", lastWords(stderr, runErr)
	}
	switch {
	case r.Status == "transcript":
		return strings.TrimSpace(r.Text), nil
	case r.Code == "no-speech":
		return "", nil
	case r.Code == "invalid-value", r.Code == "unknown-model", r.Code == "model-unavailable":
		return "", errCannot
	}
	return "", lastWords([]byte(r.Message), runErr)
}

// command runs bin and gives what it wrote on both sides.
func command(ctx context.Context, bin string, args ...string) (stdout, stderr []byte, err error) {
	return run(exec.CommandContext(ctx, bin, args...)) // #nosec G204 -- Hex, a file of ours and fixed words
}

// run runs cmd, and at the end of its context stops it with all it started.
func run(cmd *exec.Cmd) (stdout, stderr []byte, err error) {
	proc.Tree(cmd)
	cmd.WaitDelay = 2 * time.Second
	out, bad := capped{}, capped{tail: true}
	cmd.Stdout, cmd.Stderr = &out, &bad
	if err = cmd.Run(); out.over {
		err = errTooLong
	}
	return out.b.Bytes(), bad.b.Bytes(), err
}

// maxAnswer is the longest answer an engine may give, far over what can be said in MaxTime.
const maxAnswer = 1 << 20

var errTooLong = errors.New("its answer was far too long")

// capped keeps what is written to it up to maxAnswer. Over it whoever writes is cut off, or with tail what came before
// is dropped.
type capped struct {
	b          bytes.Buffer
	tail, over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len()+len(p) > maxAnswer {
		if !c.tail {
			c.over = true
			return 0, errTooLong
		}
		c.b.Reset()
	}
	return c.b.Write(p)
}

// lastWords is why a program failed, in its own words: the last line it wrote that begins with "error:", else the last
// one, for some print all their options after it. Short and without colours.
func lastWords(said []byte, err error) error {
	last := ""
	lines := strings.Split(string(said), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		l := text.Clean(lines[i])
		if why, ok := strings.CutPrefix(l, "error: "); ok && why != "" {
			last = why
			break
		}
		if last == "" {
			last = l
		}
	}
	if last != "" {
		return errors.New(text.Cut(last, 200))
	}
	if err == nil {
		return errors.New("it gave no answer")
	}
	return fmt.Errorf("it gave no answer (%w)", err)
}

// file is s as a file for another program, in a folder of its own that only this user can read. gone deletes both.
func (s Sound) file() (wav string, gone func(), err error) {
	dir, err := os.MkdirTemp("", "smithy-dictation-")
	if err != nil {
		return "", nil, err
	}
	gone = func() { _ = os.RemoveAll(dir) }
	wav = filepath.Join(dir, "sound.wav")
	if err := os.WriteFile(wav, s.wav(), 0o600); err != nil {
		gone()
		return "", nil, err
	}
	return wav, gone, nil
}

// wav is s as a WAV file.
func (s Sound) wav() []byte {
	n := uint32(len(s) * 2) // #nosec G115 -- at most MaxBytes
	b := bytes.NewBuffer(make([]byte, 0, 44+len(s)*2))
	b.WriteString("RIFF")
	_ = binary.Write(b, binary.LittleEndian, 36+n)
	b.WriteString("WAVEfmt ")
	_ = binary.Write(b, binary.LittleEndian, struct {
		Size           uint32
		Format, Chans  uint16
		Rate, ByteRate uint32
		Align, Bits    uint16
	}{16, 1, 1, Rate, Rate * 2, 2, 16})
	b.WriteString("data")
	_ = binary.Write(b, binary.LittleEndian, n)
	_ = binary.Write(b, binary.LittleEndian, []int16(s))
	return b.Bytes()
}
