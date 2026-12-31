package dictation

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/agents"
)

// line is a program of the person's own with its arguments (dictation.command): it gets a sound file and prints the
// text. {file} and {language} are filled in after the line was split, so what they stand for is never read as more
// arguments, and no shell sees any of it.
type line string

// words are the program and its arguments, ~/ at the start of one being the person's home.
func (l line) words() []string {
	home, _ := os.UserHomeDir()
	ws := agents.SplitArgs(string(l))
	for i, w := range ws {
		if rest, ok := strings.CutPrefix(w, "~/"); ok && home != "" {
			ws[i] = filepath.Join(home, rest)
		}
	}
	return ws
}

func (l line) name() string {
	if ws := l.words(); len(ws) > 0 {
		return strings.TrimSuffix(filepath.Base(ws[0]), ".exe")
	}
	return "Your program"
}

// Lacks is why the program of a command line cannot be run, "" when it can.
func Lacks(command string) string {
	ws := line(command).words()
	if len(ws) == 0 {
		return "it has no command yet. Give it one in Settings > Voice"
	}
	if _, err := exec.LookPath(ws[0]); err != nil {
		return "there is no program " + ws[0] + " on the computer where Smithy runs"
	}
	return ""
}

func (l line) hear(ctx context.Context, s Sound, lang string, _ []string) (string, error) {
	wav, gone, err := s.file()
	if err != nil {
		return "", err
	}
	defer gone()
	ws := l.words()
	fill := strings.NewReplacer("{file}", wav, "{language}", lang)
	for i := range ws[1:] {
		ws[i+1] = fill.Replace(ws[i+1])
	}
	cmd := exec.CommandContext(ctx, ws[0], ws[1:]...) // #nosec G204 -- what the person wrote in their own settings
	cmd.Dir = filepath.Dir(wav)                       // what it leaves beside the sound goes with it
	cmd.Env = agents.Scrub(os.Environ())
	stdout, stderr, err := run(cmd)
	switch {
	case ctx.Err() != nil:
		return "", ctx.Err()
	case errors.Is(err, errTooLong):
		return "", err
	case err != nil:
		return "", lastWords(stderr, err)
	}
	text := strings.TrimSpace(string(stdout))
	var a struct{ Text *string }
	if strings.HasPrefix(text, "{") && json.Unmarshal([]byte(text), &a) == nil {
		if a.Text == nil {
			return "", errors.New(`its JSON has no "text"`)
		}
		text = *a.Text
	}
	return spokenOnly(text), nil
}

// remark is all of a text in brackets, as the Whisper family writes down silence and music: [BLANK_AUDIO], (music).
var remark = regexp.MustCompile(`^(\s*(\[[^\]]*\]|\([^)]*\)))+\s*$`)

// spokenOnly is text, or nothing when it only remarks that nobody spoke.
func spokenOnly(text string) string {
	if remark.MatchString(text) {
		return ""
	}
	return strings.TrimSpace(text)
}
