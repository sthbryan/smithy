package daemon

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Zovaris/smithy/apps/cli/internal/x/testkit"
)

func fixture(t *testing.T, name string) [][]byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Split(bytes.TrimSpace(b), []byte("\n"))
}

// testdata/opencode-live-run.jsonl is a recorded `opencode run --format json` turn of OpenCode 2.7.0
// and opencode-live.jsonl what livePlugin wrote in it. The two are read in any order.
func TestOpencodeTextComesInPiecesWhicheverFileIsReadFirst(t *testing.T) {
	t.Parallel()
	run, pieces := fixture(t, "opencode-live-run.jsonl"), fixture(t, "opencode-live.jsonl")
	for at := range len(run) + 1 { // the pieces are read before line at of the run
		for late := range len(pieces) + 1 { // and this many of them at the very end
			o, r := &opencodeStream{}, &streamEmit{}
			for i := range len(run) + 1 {
				if i == at {
					for _, p := range pieces[:len(pieces)-late] {
						o.delta(p, r)
					}
				}
				if i < len(run) && !o.line(run[i], r) {
					t.Fatalf("not read: %s", run[i])
				}
			}
			for _, p := range pieces[len(pieces)-late:] {
				o.delta(p, r)
			}
			if got := strings.Join(r.texts, ""); got != o.reply() || !strings.Contains(got, "the land it crosses.") {
				t.Fatalf("at %d, %d late: streamed %q, reply %q", at, late, got, o.reply())
			}
			if at < 5 && late == 0 && len(r.texts) != len(pieces) {
				t.Fatalf("at %d: %d texts for %d pieces", at, len(r.texts), len(pieces))
			}
		}
	}
}

func TestOpencodePiecesOfSeveralPartsAndSessions(t *testing.T) {
	t.Parallel()
	o, r := &opencodeStream{}, &streamEmit{}
	piece := func(session, message, ordinal, text string) {
		o.delta([]byte(`{"sessionID":"`+session+`","assistantMessageID":"`+message+`","ordinal":`+ordinal+`,"delta":"`+text+`"}`), r)
	}
	line := func(l string) { o.line([]byte(l), r) }
	piece("sub", "x", "0", "a subagent's")
	piece("s", "m1", "0", "Look")
	line(`{"type":"step_start","sessionID":"s","part":{"messageID":"m1"}}`)
	piece("s", "m1", "0", "ing.")
	piece("s", "m1", "1", "Then") // read before the line that ends the part before it
	line(`{"type":"text","sessionID":"s","part":{"messageID":"m1","text":"Looking."}}`)
	piece("sub", "x", "0", "a subagent's")
	line(`{"type":"text","sessionID":"s","part":{"messageID":"m1","text":"Then this."}}`)
	piece("s", "m1", "1", " this.") // late: it came whole
	line(`{"type":"step_start","sessionID":"s","part":{"messageID":"m2"}}`)
	piece("s", "m1", "1", " this.")
	piece("s", "m2", "0", "Cut o") // the turn is stopped here
	want := "Looking.\n\nThen this.\n\nCut o"
	if got := strings.Join(r.texts, ""); got != want || o.reply() != want {
		t.Fatalf("streamed %q, reply %q", got, o.reply())
	}
}

// A part that ends as something else than its pieces said is not said again; the reply has it.
func TestOpencodePartThatChangedAtItsEnd(t *testing.T) {
	t.Parallel()
	o, r := &opencodeStream{}, &streamEmit{}
	o.line([]byte(`{"type":"step_start","sessionID":"s","part":{"messageID":"m"}}`), r)
	o.delta([]byte(`{"sessionID":"s","assistantMessageID":"m","ordinal":0,"delta":"Helo wor"}`), r)
	o.line([]byte(`{"type":"text","sessionID":"s","part":{"messageID":"m","text":"Hello world"}}`), r)
	if got := strings.Join(r.texts, ""); got != "Helo wor" || o.reply() != "Hello world" {
		t.Fatalf("streamed %q, reply %q", got, o.reply())
	}
}

// The plugin itself, with a stand-in for opencode: an emoji cut in two arrives whole.
func TestOpencodeLivePluginWritesWholeCharacters(t *testing.T) {
	t.Setenv(opencodeContent, "")
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	base := filepath.Join(t.TempDir(), "turn-1")
	env, file, done := opencodeLive(base)
	if env != opencodeContent+`={"plugins":["`+base+`.live"]}` {
		t.Fatalf("env %q", env)
	}
	main := base + ".mjs"
	if err := os.WriteFile(main, []byte(`import { readFileSync, writeFileSync } from "node:fs"
writeFileSync(process.argv[2] + "/plugin.mjs", readFileSync(process.argv[2] + "/index.js"))
const { default: plugin } = await import(process.argv[2] + "/plugin.mjs")
const say = (delta) => ({ type: "session.text.delta", data: { sessionID: "s", assistantMessageID: "m", ordinal: 0, delta } })
plugin.setup({ event: { subscribe: async function* () {
  yield say("a \ud83d")
  yield { type: "session.reasoning.delta", data: { sessionID: "s", assistantMessageID: "m", ordinal: 0, delta: "thinking" } }
  yield say("\ude00 café")
} } })
`), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(node, main, base+".live").CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	b, _ := os.ReadFile(file)
	o, r := &opencodeStream{}, &streamEmit{}
	o.line([]byte(`{"type":"step_start","sessionID":"s","part":{"messageID":"m"}}`), r)
	for l := range bytes.Lines(b) {
		o.delta(l, r)
	}
	if got := strings.Join(r.texts, "|"); got != "a |😀 café" {
		t.Fatalf("%q from %s", got, b)
	}
	done()
	if left, _ := filepath.Glob(base + ".live*"); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
}

func TestOpencodeOwnConfigContentIsLeftAlone(t *testing.T) {
	t.Setenv(opencodeContent, `{"model":"x/y"}`)
	if env, file, _ := opencodeLive(filepath.Join(t.TempDir(), "turn-1")); env != "" || file != "" {
		t.Fatalf("env %q file %q", env, file)
	}
}

// liveRunner runs script as the agent's CLI: $log is the turn's log and $pieces livePlugin's file.
func liveRunner(t *testing.T, agent, script string) *cliRunner {
	t.Helper()
	t.Setenv(opencodeContent, "")
	dir := t.TempDir()
	exe := filepath.Join(dir, "fake")
	if err := testkit.Exe(exe, "#!/bin/sh\nwhile [ \"$1\" != --log ]; do shift; done\nlog=$2 pieces=${2%.log}.live.jsonl\n"+script); err != nil {
		t.Fatal(err)
	}
	return &cliRunner{exe: exe, agent: agent, dir: dir, sdir: dir}
}

const (
	stepLine  = `echo '{"type":"step_start","sessionID":"s","part":{"messageID":"m"}}' >> "$log"` + "\n"
	pieceLine = `echo '{"sessionID":"s","assistantMessageID":"m","ordinal":0,"delta":"Half a "}' >> "$pieces"` + "\n"
	textLine  = `echo '{"type":"text","sessionID":"s","part":{"messageID":"m","text":"Half a loaf."}}' >> "$log"` + "\n"
)

func TestOpencodeTurnStreamsAndEndsAsItWasStreamed(t *testing.T) {
	for name, c := range map[string]struct{ script, texts, reply string }{
		"pieces, then the whole": {stepLine + pieceLine + "sleep 0.3\n" + textLine, "Half a |loaf.", "Half a loaf."},
		"no final message":       {stepLine + pieceLine, "Half a ", "Half a"},
		"a version with none":    {stepLine + textLine, "Half a loaf.", "Half a loaf."},
	} {
		t.Run(name, func(t *testing.T) {
			r, e := liveRunner(t, "opencode", c.script), &streamEmit{}
			reply, err := r.Turn(context.Background(), "hi", nil, e)
			if got := strings.Join(e.texts, "|"); err != nil || got != c.texts || reply != c.reply {
				t.Fatalf("streamed %q, reply %q, %v", got, reply, err)
			}
		})
	}
}

// stopEmit stops the turn once it said something.
type stopEmit struct {
	streamEmit
	stop func()
}

func (e *stopEmit) Text(t string) { e.streamEmit.Text(t); e.stop() }

func TestStoppedOpencodeTurnKeepsWhatItWrote(t *testing.T) {
	r := liveRunner(t, "opencode", stepLine+pieceLine+"exec sleep 30\n")
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	reply, err := r.Turn(ctx, "hi", nil, &stopEmit{stop: stop})
	if !errors.Is(err, context.Canceled) || reply != "Half a" {
		t.Fatalf("reply %q, %v", reply, err)
	}
}

// codex exec --json has no pieces: each message shows once it is written, not only the last at the end.
func TestCodexShowsEachMessageWhenItIsWritten(t *testing.T) {
	r, e := liveRunner(t, "codex", `cat >> "$log" <<'X'
{"type":"turn.started"}
{"type":"item.completed","item":{"id":"i0","type":"reasoning","text":"Thinking"}}
{"type":"item.completed","item":{"id":"i1","type":"agent_message","text":"I read it first."}}
{"type":"item.completed","item":{"id":"i2","type":"command_execution","command":"ls","aggregated_output":"","status":"completed"}}
{"type":"item.completed","item":{"id":"i3","type":"agent_message","text":"Done."}}
{"type":"turn.completed","usage":{"input_tokens":1,"output_tokens":1}}
X
printf Done. > "${log%.log}.answer"
`), &streamEmit{}
	reply, err := r.Turn(context.Background(), "hi", nil, e)
	if got := strings.Join(e.texts, "|"); err != nil || got != "I read it first.|\n\nDone." || reply != "Done." || len(e.tools) != 1 {
		t.Fatalf("streamed %q, reply %q, tools %v, %v", got, reply, e.tools, err)
	}
}

func TestACPTextComesBeforeItsLineEnds(t *testing.T) {
	r, e := liveRunner(t, "acp:agy", `printf 'caf\303' >> "$log"; sleep 0.3; printf '\251 {"type":"x"}\nend' >> "$log"`+"\n"), &streamEmit{}
	reply, err := r.Turn(context.Background(), "hi", nil, e)
	if got := strings.Join(e.texts, ""); err != nil || got != "café {\"type\":\"x\"}\nend" || got != reply || e.texts[0] != "caf" {
		t.Fatalf("streamed %q, reply %q, %v", e.texts, reply, err)
	}
}

func TestTailReadsWholeCharactersAndJudgesJSONWhole(t *testing.T) {
	t.Parallel()
	f := filepath.Join(t.TempDir(), "log")
	open, lines := tail{path: f, open: true}, tail{path: f}
	for _, s := range []struct{ add, open, lines string }{
		{"a 日\xe6", "a 日", ""},
		{"\x9c", "", ""},
		{"\xac b", "本 b", ""},
		{"\n{\"type\":", "\n", "a 日本 b\n"},
		{"1}\n", "{\"type\":1}\n", "{\"type\":1}\n"},
	} {
		h, err := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = h.WriteString(s.add)
		h.Close()
		if b, _ := open.read(false); string(b) != s.open {
			t.Fatalf("after %q: %q, want %q", s.add, b, s.open)
		}
		if b, _ := lines.read(false); string(b) != s.lines {
			t.Fatalf("by line, after %q: %q, want %q", s.add, b, s.lines)
		}
	}
}
