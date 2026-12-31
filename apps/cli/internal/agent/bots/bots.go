// Package bots reads what a bot is: a Markdown file with a short header and its instructions. A bot
// has no code of its own; what every bot may and may not do is in the daemon.
package bots

import (
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Zovaris/smithy/apps/cli/internal/agent/roles"
	"github.com/Zovaris/smithy/apps/cli/internal/data/config"
	"github.com/Zovaris/smithy/apps/cli/internal/install/layout"
	"github.com/Zovaris/smithy/apps/cli/internal/x/fsx"
	"github.com/Zovaris/smithy/apps/cli/internal/x/lazyre"
)

// Default is the main bot of an install where nobody chose another one.
const Default = "smithy"

// MainKey is the setting that names the main bot. It is set from the first start of a new install on; one
// from before it has none, and keeps listing every bot that comes with smithy.
const MainKey = "bots.main"

// Main is the bot that answers where a channel, a routine or a conversation names none: the one MainKey
// names, while there is such a bot.
func Main() string {
	name, err := config.UserGet(MainKey, Default)
	if err != nil || name == Default || !ValidName(name) {
		return Default
	}
	if _, _, err := Text(name); err != nil {
		return Default
	}
	return name
}

// Whether a bot merges what it built by itself or asks. A bot that says neither follows auto.merge.
const (
	Auto   = "auto"
	Manual = "manual"
)

// MaxInstructions is the longest a bot's instructions can be, in characters.
const MaxInstructions = 20000

// Bot is one bot. Role (of the roster) or Model says which model it runs on, neither for the default.
type Bot struct {
	Name, About, Role, Effort, Autonomy string
	Face                                string // see FaceParts, "" for the one its name gives
	Like                                string // the bot that comes with smithy whose instructions it has, before its own
	Model                               roles.Entry
	Skills                              []string
	Instructions                        string
}

// own are the bots that come with smithy; a file of the same name in Dir replaces one.
//
//go:embed *.md
var own embed.FS

var (
	nameRe  = lazyre.Lazy(`^[a-z0-9][a-z0-9_-]{0,31}$`)
	skillRe = lazyre.Lazy(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,63}$`)
)

// ValidName reports whether name can be a bot's.
func ValidName(name string) bool { return nameRe.MatchString(name) }

// Dir is where the user's bots are, one <name>.md each.
func Dir() string { return filepath.Join(layout.Home(), "bots") }

// Load reads the bot name ("" for Main). One that comes with smithy loads whether it is listed or not.
func Load(name string) (Bot, error) {
	if name == "" {
		name = Main()
	}
	if !ValidName(name) {
		return Bot{}, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	raw, _, err := Text(name)
	if err != nil {
		return Bot{}, err
	}
	b, err := parse(name, raw)
	if err != nil {
		return Bot{}, fmt.Errorf("bot %s: %w", name, err)
	}
	return b, nil
}

// Path is where the file of the bot name is, or would be.
func Path(name string) string { return filepath.Join(Dir(), name+".md") }

// Text is the whole file of the bot name; ours reports that it is the one that comes with smithy.
func Text(name string) (s string, ours bool, err error) {
	if !ValidName(name) {
		return "", false, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	raw, err := os.ReadFile(Path(name))
	if errors.Is(err, fs.ErrNotExist) {
		if raw, err = own.ReadFile(name + ".md"); err != nil {
			return "", false, fmt.Errorf("there is no bot %s: write it in %s", name, Path(name))
		}
		return string(raw), true, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("bot %s: %w", name, err)
	}
	return string(raw), false, nil
}

// Names lists the bots there are: Main first, then the others by name. Those that come with smithy are
// among them only without MainKey; with it they are what a new bot can start from (Shipped).
func Names() []string {
	main := Main()
	var out []string
	if v, _ := config.UserGet(MainKey, ""); v == "" {
		out = slices.DeleteFunc([]string{Default, "ideas"}, func(n string) bool { return n == main }) // what came with it then
	}
	for _, n := range Files() {
		if n != main && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return append([]string{main}, out...)
}

// Files are the bots with a file in Dir, by name.
func Files() []string {
	var out []string
	l, _ := os.ReadDir(Dir())
	for _, e := range l {
		if n, ok := strings.CutSuffix(e.Name(), ".md"); ok && !e.IsDir() && ValidName(n) {
			out = append(out, n)
		}
	}
	return out
}

// Shipped are the names of the bots that come with smithy, Default first.
func Shipped() []string {
	out := []string{Default}
	l, _ := own.ReadDir(".")
	for _, e := range l {
		if n := strings.TrimSuffix(e.Name(), ".md"); n != Default {
			out = append(out, n)
		}
	}
	return out
}

// Like is the file of a new bot that starts as the shipped one name: what it is for, and its instructions
// by reference, so an update of smithy improves them there too.
func Like(name string) string {
	b, _ := LoadShipped(name)
	return "---\nabout: " + b.About + "\nlike: " + name + "\n---\n"
}

// LoadShipped reads the bot name as it comes with smithy, whatever file of the same name there is.
func LoadShipped(name string) (Bot, error) {
	raw, err := own.ReadFile(name + ".md")
	if err != nil {
		return Bot{}, fmt.Errorf("no bot %s comes with Smithy", name)
	}
	return parse(name, string(raw))
}

// Ships reports whether a bot name comes with smithy, replaced or not.
func Ships(name string) bool {
	_, err := own.ReadFile(name + ".md")
	return err == nil
}

// File is the text of a bot file: the header's keys that have a value, one line each, then the instructions.
func File(head [][2]string, instructions string) string {
	s := "---\n"
	for _, kv := range head {
		if v := strings.Join(strings.Fields(kv[1]), " "); v != "" {
			s += kv[0] + ": " + v + "\n"
		}
	}
	return s + "---\n" + strings.TrimSpace(instructions) + "\n"
}

// Check is the bot that text would be under name, or why it would be none. It writes nothing.
func Check(name, text string) (Bot, error) {
	if !ValidName(name) {
		return Bot{}, fmt.Errorf("bot %q: a name takes up to 32 lowercase letters, digits, - and _", name)
	}
	return parse(name, text)
}

// Save writes the file of the bot name, once it reads as one.
func Save(name, text string) error {
	if _, err := Check(name, text); err != nil {
		return err
	}
	if err := os.MkdirAll(Dir(), 0o700); err != nil {
		return err
	}
	return fsx.WriteAtomic(Path(name), []byte(strings.TrimRight(text, "\n")+"\n"), 0o600)
}

// Remove takes away your file of the bot name; one that comes with smithy is itself again. The file goes to
// archived/ in the same folder, since you wrote it: moved back, the bot is there again with its conversations.
func Remove(name string) error {
	if _, ours, err := Text(name); err != nil || ours {
		return cmp.Or(err, fmt.Errorf("the bot %s comes with smithy: it has no file to delete", name))
	}
	dir := archive()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	to := filepath.Join(dir, name+".md")
	for i := 2; ; i++ {
		if _, err := os.Lstat(to); errors.Is(err, fs.ErrNotExist) {
			return os.Rename(Path(name), to)
		} else if err != nil {
			return err
		}
		to = filepath.Join(dir, fmt.Sprintf("%s.%d.md", name, i))
	}
}

func archive() string { return filepath.Join(Dir(), "archived") }

var keptRe = lazyre.Lazy(`^([a-z0-9][a-z0-9_-]{0,31})(?:\.(\d{1,6}))?\.md$`)

// kept are the files Remove left of each bot, the last one last.
func kept() map[string][]string {
	at := map[string]map[int]string{}
	l, _ := os.ReadDir(archive())
	for _, e := range l {
		m := keptRe.FindStringSubmatch(e.Name())
		if m == nil || !e.Type().IsRegular() {
			continue
		}
		n, _ := strconv.Atoi(m[2])
		if at[m[1]] == nil {
			at[m[1]] = map[int]string{}
		}
		at[m[1]][n] = filepath.Join(archive(), e.Name())
	}
	out := map[string][]string{}
	for name, files := range at {
		for _, n := range slices.Sorted(maps.Keys(files)) {
			out[name] = append(out[name], files[n])
		}
	}
	return out
}

// Archived is the text of each bot Remove took away, as it was last, by name. A bot that is there again, or
// comes with smithy, is not one of them.
func Archived() map[string]string {
	out := map[string]string{}
	for name, files := range kept() {
		if _, _, err := Text(name); err == nil {
			continue
		}
		if b, err := os.ReadFile(files[len(files)-1]); err == nil {
			out[name] = string(b)
		}
	}
	return out
}

// Forget deletes what Remove kept of the bot name.
func Forget(name string) error {
	files := kept()[name]
	if len(files) == 0 {
		return fmt.Errorf("no bot %s is archived", name)
	}
	var errs []error
	for _, f := range files {
		errs = append(errs, os.Remove(f))
	}
	return errors.Join(errs...)
}

// parse reads a bot file: "key: value" lines between two --- lines, which may be left out, then the
// instructions. A key it does not know is an error, so a typo never passes for a setting.
func parse(name, s string) (Bot, error) {
	b := Bot{Name: name}
	s = strings.ReplaceAll(strings.TrimPrefix(s, "\ufeff"), "\r\n", "\n")
	if rest, ok := strings.CutPrefix(s, "---\n"); ok {
		head, body, ok := strings.Cut("\n"+rest, "\n---\n")
		if !ok {
			return b, errors.New("the header has no closing ---")
		}
		s = body
		for _, l := range strings.Split(head, "\n") {
			if l = strings.TrimSpace(l); l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			k, v, ok := strings.Cut(l, ":")
			if !ok {
				return b, fmt.Errorf("%q is not key: value", l)
			}
			if err := b.set(strings.TrimSpace(k), strings.TrimSpace(v)); err != nil {
				return b, err
			}
		}
	}
	b.Instructions = strings.TrimSpace(s)
	if b.Like != "" {
		if utf8.RuneCountInString(b.Instructions) > MaxInstructions {
			return b, fmt.Errorf("its instructions are over %d characters", MaxInstructions)
		}
		of, err := LoadShipped(b.Like)
		if err != nil {
			return b, err
		}
		b.About = cmp.Or(b.About, of.About)
		b.Instructions = strings.TrimSpace(renamed(of.Instructions, b.Like, name) + "\n\n" + b.Instructions)
		return b, b.oneModel()
	}
	switch {
	case b.oneModel() != nil:
		return b, b.oneModel()
	case b.Instructions == "":
		return b, errors.New("it has no instructions")
	case utf8.RuneCountInString(b.Instructions) > MaxInstructions:
		return b, fmt.Errorf("its instructions are over %d characters", MaxInstructions)
	}
	return b, nil
}

func (b *Bot) oneModel() error {
	if b.Role != "" && b.Model.Agent != "" {
		return errors.New("role and model both pick the model: keep one")
	}
	return nil
}

// renamed is the instructions of the shipped bot of, told to the bot name.
func renamed(s, of, name string) string {
	if rest, ok := strings.CutPrefix(s, "You are "+of+" "); ok {
		return "You are " + name + " " + rest
	}
	return "Your name is " + name + ". " + s
}

func (b *Bot) set(k, v string) (err error) {
	if v == "" {
		return nil
	}
	switch k {
	case "about":
		b.About = v
	case "role":
		b.Role = v
	case "effort":
		b.Effort = v
	case "model":
		if b.Model, err = roles.Parse(v); err == nil && b.Model.Agent == roles.Session {
			err = errors.New("model: session means nothing here; leave model out for the default one")
		}
		return err
	case "face":
		if err := checkFace(v); err != nil {
			return err
		}
		b.Face = v
	case "like":
		if _, err := own.ReadFile(v + ".md"); err != nil {
			return fmt.Errorf("like: %q does not come with Smithy; it must be one of %s", v, strings.Join(Shipped(), ", "))
		}
		b.Like = v
	case "autonomy":
		if v != Auto && v != Manual {
			return errors.New("autonomy must be auto or manual")
		}
		b.Autonomy = v
	case "skills":
		for _, n := range strings.Split(v, ",") {
			if n = strings.TrimSpace(n); n == "" {
				continue
			}
			if !skillRe.MatchString(n) {
				return fmt.Errorf("skills: %q is no skill name", n)
			}
			b.Skills = append(b.Skills, n)
		}
	default:
		return fmt.Errorf("it does not know %q (about, role, model, effort, skills, autonomy, face, like)", k)
	}
	return nil
}
