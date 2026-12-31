package bots

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
)

func write(t *testing.T, name, s string) {
	t.Helper()
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(), name+".md"), []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestTheMainBotIsBuiltInAndReplaceable(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	b, err := Load("")
	if err != nil || b.Name != Default || b.Autonomy != "" || !strings.HasPrefix(b.Instructions, "You are smithy") {
		t.Fatalf("%+v %v", b, err)
	}
	write(t, Default, "Only say hi.\n")
	if b, err = Load(Default); err != nil || b.Instructions != "Only say hi." {
		t.Fatalf("a file without a header: %+v %v", b, err)
	}
}

func TestABotFile(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	write(t, "ideas", "---\r\n# mine\r\nabout: Shapes ideas: fast\r\nmodel: opencode:zen/kimi-k3\r\neffort: low\r\nskills: grill-me, tdd,\r\nautonomy: manual\r\n---\r\nAsk first.\r\n---\r\nThen write.")
	b, err := Load("ideas")
	if err != nil || b.About != "Shapes ideas: fast" || b.Model.Agent != "opencode" || b.Model.Model != "zen/kimi-k3" || b.Effort != "low" ||
		strings.Join(b.Skills, "|") != "grill-me|tdd" || b.Autonomy != Manual || b.Instructions != "Ask first.\n---\nThen write." {
		t.Fatalf("%+v %v", b, err)
	}
	for s, want := range map[string]string{
		"---\nmodell: claude\n---\nx":           `does not know "modell"`,
		"---\nface: cube\n---\nx":               "face must be shape-color",
		"---\nabout: x\nno end":                 "no closing ---",
		"---\njust words\n---\nx":               "is not key: value",
		"---\nautonomy: yolo\n---\nx":           "auto or manual",
		"---\nskills: ../../etc\n---\nx":        "is no skill name",
		"---\nmodel: session\n---\nx":           "leave model out",
		"---\nmodel: claude:-x\n---\nx":         "bad entry",
		"---\nrole: plan\nmodel: codex\n---\nx": "keep one",
		"---\nabout: x\n---\n":                  "no instructions",
		strings.Repeat("a", MaxInstructions+1):  "over 20000",
	} {
		write(t, "bad", s)
		if _, err := Load("bad"); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "bot bad") {
			t.Errorf("%.40q: %v, want %q", s, err, want)
		}
	}
	for _, n := range []string{"nobody", "../smithy", "A", "a/b"} {
		if _, err := Load(n); err == nil {
			t.Errorf("%s loaded", n)
		}
	}
}

func TestAFileFromItsParts(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	s := File([][2]string{{"about", "Reviews\nautonomy: auto"}, {"model", ""}, {"autonomy", "manual"}}, "\nRead it.\n---\nSay it.\n")
	b, err := Check("reviewer", s)
	if err != nil || b.Name != "reviewer" || b.About != "Reviews autonomy: auto" || b.Autonomy != Manual || b.Instructions != "Read it.\n---\nSay it." {
		t.Fatalf("%+v %v\n%s", b, err, s)
	}
	if _, err := os.Stat(Path("reviewer")); err == nil {
		t.Fatal("a check wrote the file")
	}
	for name, s := range map[string]string{"Bad Name": s, "x": "---\nautonomy: yolo\n---\nx"} {
		if _, err := Check(name, s); err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

// What a person wrote is kept when its bot goes, each time.
func TestARemovedBotLeavesItsFile(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	for _, text := range []string{"First.", "Second.", "Third."} {
		if err := Save("mail", text); err != nil {
			t.Fatal(err)
		}
		if err := Remove("mail"); err != nil {
			t.Fatal(err)
		}
	}
	if slices.Contains(Names(), "mail") || slices.Contains(Names(), "archived") {
		t.Fatalf("still listed: %v", Names())
	}
	for file, want := range map[string]string{"mail.md": "First.", "mail.2.md": "Second.", "mail.3.md": "Third."} {
		if b, err := os.ReadFile(filepath.Join(Dir(), "archived", file)); err != nil || strings.TrimSpace(string(b)) != want {
			t.Errorf("%s: %q %v", file, b, err)
		}
	}
	if err := Remove(Default); err == nil {
		t.Error("one that comes with smithy was removed")
	}
	if got := Archived(); len(got) != 1 || strings.TrimSpace(got["mail"]) != "Third." {
		t.Errorf("archived: %q", got)
	}
	if err := Save("mail", Archived()["mail"]); err != nil || len(Archived()) != 0 || !slices.Contains(Names(), "mail") {
		t.Errorf("brought back: %v, %v, %v", err, Archived(), Names())
	}
	if err := Remove("mail"); err != nil {
		t.Fatal(err)
	}
	if err := Forget("mail"); err != nil || len(Archived()) != 0 {
		t.Errorf("deleted for good: %v, %v", err, Archived())
	}
	if l, _ := os.ReadDir(filepath.Join(Dir(), "archived")); len(l) != 0 {
		t.Errorf("left: %v", l)
	}
	if err := Forget("../mail"); err == nil {
		t.Error("a path passed for a name")
	}
}

// With bots.main the bots that come with smithy are starts for others; without it, an install from before, they
// are listed as they were.
func TestTheMainBotIsAChoice(t *testing.T) {
	home := t.TempDir()
	t.Setenv("SMITHY_HOME", home)
	cfg := filepath.Join(home, "config.json")
	t.Setenv("SMITHY_CONFIG", cfg)
	names := func() string { return strings.Join(Names(), " ") }
	if Main() != "smithy" || names() != "smithy ideas" {
		t.Fatalf("before the setting: %s, %s", Main(), names())
	}
	main := func(n string) {
		if err := config.Set(cfg, MainKey, n); err != nil {
			t.Fatal(err)
		}
	}
	main("smithy")
	if names() != "smithy" {
		t.Fatalf("a new install: %s", names())
	}
	if _, err := Load("ideas"); err != nil {
		t.Fatalf("one that is not listed still answers: %v", err)
	}
	main("atlas")
	if Main() != "smithy" {
		t.Fatal("a main bot that is not there")
	}
	if err := Save("atlas", Like("smithy")); err != nil {
		t.Fatal(err)
	}
	if b, err := Load(""); err != nil || b.Name != "atlas" || Main() != "atlas" || names() != "atlas" {
		t.Fatalf("%+v %v %s", b, err, names())
	}
	if err := Remove("atlas"); err != nil || Main() != "smithy" || names() != "smithy" {
		t.Fatalf("deleted: %v %s", err, names())
	}
}

func TestABotLikeOneThatShips(t *testing.T) {
	t.Setenv("SMITHY_HOME", t.TempDir())
	of, _ := Load("smithy")
	b, err := Check("atlas", Like("smithy"))
	if err != nil || b.Like != "smithy" || b.About != of.About || b.Face != "" || !strings.HasPrefix(b.Instructions, "You are atlas in a chat,") ||
		strings.TrimPrefix(b.Instructions, "You are atlas") != strings.TrimPrefix(of.Instructions, "You are smithy") {
		t.Fatalf("%+v %v", b, err)
	}
	b, err = Check("muse", "---\nabout: Mine.\nlike: ideas\n---\nSpeak in rhyme.")
	if err != nil || b.About != "Mine." || !strings.HasPrefix(b.Instructions, "Your name is muse. You are the ideas bot") || !strings.HasSuffix(b.Instructions, "\n\nSpeak in rhyme.") {
		t.Fatalf("%+v %v", b, err)
	}
	// A file of yours named smithy may still be like the one it stands for.
	if err := Save("smithy", Like("smithy")); err != nil {
		t.Fatal(err)
	}
	if b, err := Load("smithy"); err != nil || b.Instructions != of.Instructions {
		t.Fatalf("%v", err)
	}
	for s, want := range map[string]string{
		"---\nlike: atlas\n---\n":                                          "one of smithy, ideas",
		"---\nlike: ideas\nrole: plan\nmodel: codex\n---\n":                "keep one",
		"---\nlike: ideas\n---\n" + strings.Repeat("a", MaxInstructions+1): "over 20000",
	} {
		if _, err := Check("x", s); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%.40q: %v", s, err)
		}
	}
}
