package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/codemode"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/surface/mcp"
)

// The skill about-smithy tells agents and people what to type, so every name in it has to exist. Read are its code
// spans and code blocks; a tool is one that the words "tool" or "tools" stand before, or that has an underscore.

const aboutRoot = "../../../.."

var (
	fenceRe  = regexp.MustCompile("(?s)```[a-z]*\n(.*?)```")
	spanRe   = regexp.MustCompile("`([^`\n]+)`")
	callRe   = regexp.MustCompile(`(?:^|[\s/(])smithy ([a-z][a-z-]*)([^\n|;]*)`)
	quotedRe = regexp.MustCompile(`"[^"]*"|'[^']*'?|<[^>]*>`)
	flagRe   = regexp.MustCompile(`(?:^|\s)(--[a-z][a-z-]*)`)
	keyRe    = regexp.MustCompile(`^[a-z]+(\.[a-z_]+)+$`)
	fileRe   = regexp.MustCompile(`\.(md|json|log|html|sh|net|com|test|db)$`)
	toolsRe  = regexp.MustCompile("\\btools? ((?:`[a-z_]+`(?:, | and )?)+)")
	snakeRe  = regexp.MustCompile(`^[a-z]+(_[a-z]+)+$`)
	slashRe  = regexp.MustCompile(`^/([a-z]+)(?: [a-z]+)?$`)
	pageRe   = regexp.MustCompile(`^#/([a-z]+)$`)
)

// notTools are the words with an underscore that name something else.
var notTools = []string{"slack_app", "pr_opened", "pr_red", "issue_labeled"}

// aboutNames is what the code has to offer, beside commands and the settings.
type aboutNames struct{ tools, slash, pages []string }

func loadAboutNames(t *testing.T) aboutNames {
	t.Helper()
	n := aboutNames{tools: append(mcp.BuiltinNames(), codemode.ToolName)}
	for _, x := range mcp.AppsTools(nil) {
		n.tools = append(n.tools, x.Name)
	}
	grab := func(file, re string) (out []string) {
		b, err := os.ReadFile(filepath.Join(aboutRoot, file))
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(re).FindAllStringSubmatch(string(b), -1) {
			out = append(out, m[1])
		}
		if len(out) == 0 {
			t.Fatalf("%s: nothing matches %s", file, re)
		}
		return out
	}
	n.slash = append(grab("apps/cli/internal/surface/tui/chat/chat_popup.go", `(?m)^\t\{"([a-z]+)", "`), "refine") // a skill of its own
	n.pages = append(grab("apps/web/src/lib/router.ts", `id: "([a-z]+)"`), grab("apps/web/src/lib/router.ts", `item\("[^"]+", "([a-z]+)"`)...)
	n.pages = append(n.pages, grab("apps/web/src/lib/router.ts", `(?m)^  ([a-z]+): "[a-z]+",$`)...) // older addresses
	n.pages = append(n.pages, grab("apps/web/src/lib/router.ts", `AUTOMATIONS: Page = "([a-z]+)"`)...)
	return n
}

// aboutWrong lists what text names and the code does not have, and how many names it looked at.
func aboutWrong(text string, n aboutNames) (wrong []string, seen int) {
	check := func(ok bool, format string, a ...any) {
		if seen++; !ok {
			wrong = append(wrong, fmt.Sprintf(format, a...))
		}
	}
	var code []string
	rest := fenceRe.ReplaceAllStringFunc(text, func(s string) string {
		code = append(code, strings.ReplaceAll(fenceRe.FindStringSubmatch(s)[1], "\\\n", " "))
		return ""
	})
	for _, m := range toolsRe.FindAllStringSubmatch(rest, -1) {
		for _, s := range spanRe.FindAllStringSubmatch(m[1], -1) {
			check(slices.Contains(n.tools, s[1]), "tool %s", s[1])
		}
	}
	for _, m := range spanRe.FindAllStringSubmatch(rest, -1) {
		s := m[1]
		code = append(code, s)
		switch {
		case keyRe.MatchString(s) && !fileRe.MatchString(s):
			check(knownSetting(s), "setting %s", s)
		case snakeRe.MatchString(s) && !slices.Contains(notTools, s):
			check(slices.Contains(n.tools, s), "tool %s", s)
		case slashRe.MatchString(s):
			check(slices.Contains(n.slash, slashRe.FindStringSubmatch(s)[1]), "slash command %s", s)
		case pageRe.MatchString(s):
			check(slices.Contains(n.pages, pageRe.FindStringSubmatch(s)[1]), "page %s", s)
		case strings.HasPrefix(s, "--"):
			f := strings.Fields(s)[0]
			check(anyFlag(f), "flag %s", f)
		}
	}
	for _, block := range code {
		for _, m := range callRe.FindAllStringSubmatch(block, -1) {
			name, line := m[1], m[2]
			if i := strings.Index(line, " #"); i >= 0 {
				line = line[:i]
			}
			_, ok := commands[name]
			ok = ok || name == "help" // answered before the table
			if check(ok, "command smithy %s", name); !ok {
				continue
			}
			args := strings.Fields(line)
			sub := ""
			if len(args) > 0 && regexp.MustCompile(`^[a-z][a-z-]*$`).MatchString(args[0]) {
				sub = args[0]
				check(hasSub(name, sub), "command smithy %s %s", name, sub)
			}
			for _, f := range flagRe.FindAllStringSubmatch(quotedRe.ReplaceAllString(line, ""), -1) {
				check(hasFlag(name, sub, f[1]), "flag smithy %s %s %s", name, sub, f[1])
			}
			if name == "config" && len(args) > 1 && !strings.HasPrefix(args[1], "<") {
				check(knownSetting(args[1]), "setting %s", args[1])
			}
		}
	}
	return wrong, seen
}

func knownSetting(key string) bool {
	return key == config.ChannelsKey || slices.ContainsFunc(config.Known, func(s config.Setting) bool { return s.Key == key })
}

// anyFlag is whether some command the skill explains takes flag, for one that stands alone in a sentence.
func anyFlag(flag string) bool {
	for _, name := range []string{"cron", "config", "auth", "uninstall"} {
		if hasFlag(name, "", flag) {
			return true
		}
		for sub := range commands[name].subs {
			if hasFlag(name, sub, flag) {
				return true
			}
		}
	}
	return false
}

func hasFlag(name, sub, flag string) bool {
	c := commands[name]
	if fs, ok := c.subs[sub]; ok {
		_, ok = fs[flag]
		return ok
	}
	_, ok := c.flags[flag]
	return ok
}

// hasSub is whether the usage of a command gives sub as a word to type: on a line of its own or in its synopsis.
func hasSub(name, sub string) bool {
	c := commands[name]
	if _, ok := c.subs[sub]; ok || subUsage(name, c.usage, sub) != "" {
		return true
	}
	word := regexp.MustCompile(`(^|[\s\[|<(])` + regexp.QuoteMeta(sub) + `($|[\s\]|>)])`)
	for _, l := range strings.Split(c.usage, "\n") {
		t := strings.TrimSpace(l)
		if (strings.HasPrefix(t, "usage:") || strings.HasPrefix(t, "smithy "+name) || strings.HasPrefix(t, "|")) && word.MatchString(t) {
			return true
		}
	}
	return name == "guide" && guideTopics[sub] != ""
}

func TestAboutSmithyNamesExist(t *testing.T) {
	n := loadAboutNames(t)
	files, _ := filepath.Glob(filepath.Join(aboutRoot, "skills/about-smithy/references/*.md"))
	total := 0
	for _, f := range append(files, filepath.Join(aboutRoot, "skills/about-smithy/SKILL.md")) {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		wrong, seen := aboutWrong(string(b), n)
		total += seen
		for _, w := range wrong {
			t.Errorf("skills/about-smithy/%s names what the code does not have: %s", filepath.Base(f), w)
		}
	}
	if len(files) < 4 || total < 150 {
		t.Errorf("read %d names in %d references: the check does not see the skill any more", total, len(files))
	}
}

// The check itself: each kind of name is found when it is wrong, and let through when it is right.
func TestAboutSmithyCheckCatches(t *testing.T) {
	n := loadAboutNames(t)
	for text, want := range map[string]string{
		"run `smithy remot on`":                               "command smithy remot",
		"run `smithy remote start`":                           "command smithy remote start",
		"`smithy cron add x --prompt \"a\" --whenever \"b\"`": "flag smithy cron add --whenever",
		"```bash\nsmithy artifact add a.html --name x\n```":   "flag smithy artifact add --name",
		"`smithy config get daemon.mod`":                      "setting daemon.mod",
		"the setting `daemon.mod`":                            "setting daemon.mod",
		"the tools `ask` and `artefact`":                      "tool artefact",
		"call `secret_calls`":                                 "tool secret_calls",
		"type `/bot`":                                         "slash command /bot",
		"open `#/bot`":                                        "page #/bot",
	} {
		if wrong, _ := aboutWrong(text, n); len(wrong) == 0 || !slices.Contains(wrong, want) {
			t.Errorf("%s: got %q, want %q", text, wrong, want)
		}
	}
	right := "`smithy remote on`, `smithy config get daemon.mode`, the tool `ask`, `/bots`, `#/bots`, `report.html`"
	if wrong, seen := aboutWrong(right, n); len(wrong) > 0 || seen < 6 {
		t.Errorf("right names: %q, %d seen", wrong, seen)
	}
}
