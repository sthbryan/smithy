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
	"runtime"
	"strings"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/proc"
	"github.com/Zovaris/smithy/apps/cli/internal/x/text"
)

// hex is Hex (github.com/anomalyco/hex, 3.x) by its command line, which works with the app closed too.
type hex struct{ bin string }

// hexModel is the model of Hex that knows most European languages, for when the chosen one lacks the language: on an
// English system Hex starts with one that only knows English.
const hexModel = "parakeet_v3"

// findHex is the Hex of this machine, nil without one. SMITHY_HEX names another program, or "off" for none.
func findHex() engine {
	switch env := strings.TrimSpace(os.Getenv("SMITHY_HEX")); env {
	case "":
	case "off":
		return nil
	default:
		return hex{env}
	}
	home, _ := os.UserHomeDir()
	if bin := hexIn(runtime.GOOS, home, "/Applications"); bin != "" {
		return hex{bin}
	}
	return nil
}

func hexIn(goos, home, apps string) string {
	switch goos {
	case "darwin":
		for _, d := range []string{apps, filepath.Join(home, "Applications")} {
			c := filepath.Join(d, "Hex.app", "Contents")
			// The Hex from before 2.0 has the same name and no command line: running it would open its window.
			if b, err := os.ReadFile(filepath.Join(c, "Info.plist")); err == nil && bytes.Contains(b, []byte("anomaly.hex")) { // #nosec G304 -- a fixed path
				return filepath.Join(c, "MacOS", "hex")
			}
		}
		return ""
	case "windows":
		home = filepath.Join(os.Getenv("APPDATA"), "hex")
	default:
		home = filepath.Join(home, ".local", "share", "hex")
	}
	// Other programs are called hex too: this one has been used here when its data folder is there.
	if fi, err := os.Stat(home); err != nil || !fi.IsDir() {
		return ""
	}
	p, _ := exec.LookPath("hex")
	return p
}

func (h hex) hear(ctx context.Context, s Sound, lang string, likely []string) (string, error) {
	dir, err := os.MkdirTemp("", "smithy-dictation-") // only this user can read it
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "sound.wav")
	if err := os.WriteFile(wav, s.wav(), 0o600); err != nil {
		return "", err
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
	cmd := exec.CommandContext(ctx, h.bin, append([]string{"transcribe", wav, "--json"}, args...)...) // #nosec G204 -- Hex, a file of ours and fixed words
	proc.Tree(cmd)
	cmd.WaitDelay = 2 * time.Second
	var stdout bytes.Buffer
	cmd.Stdout = &stdout
	runErr := cmd.Run() // a refusal is an answer too: Hex exits with 1 and says why on stdout
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	var r struct{ Status, Text, Code, Message string }
	if err := json.Unmarshal(stdout.Bytes(), &r); err != nil {
		if runErr == nil {
			runErr = err
		}
		return "", fmt.Errorf("Hex gave no answer: %w", runErr) //nolint:staticcheck // Hex is a name
	}
	switch {
	case r.Status == "transcript":
		return strings.TrimSpace(r.Text), nil
	case r.Code == "no-speech":
		return "", nil
	case r.Code == "invalid-value", r.Code == "unknown-model", r.Code == "model-unavailable":
		return "", errCannot
	}
	return "", fmt.Errorf("Hex: %s", text.Clean(r.Message)) //nolint:staticcheck // Hex is a name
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
