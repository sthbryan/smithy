// Package catalog is the one table of the agent CLIs smithy drives. It imports nothing from smithy,
// so every package (pool included) can read it; agents re-exports it as agents.KnownCLIs.
package catalog

// Agent is one agent CLI and what smithy knows about it.
type Agent struct {
	Name     string   // the CLI kind, as AGENT_CLI and settings name it
	Display  string   // how the TUI and the web name it
	Bin      string   // the executable on PATH
	Install  string   // its maker's own command to install it, one that needs no Node when there is one
	Windows  string   // the same for PowerShell, when Install is a shell script there is another for
	Npm      string   // its npm package, when Install is not npm: deploy/docker installs only from npm, never a downloaded script
	Builds   bool     // that package runs a script of its own when it is installed, which pnpm asks to be told of
	Mise     string   // its name in mise's registry, "" when it is not there or only stands for its npm package
	Brew     string   // what brew install takes for it, on macOS and Linux
	Effort   bool     // takes an effort flag; the rest only get $AGENT_EFFORT
	Skills   bool     // `smithy skills install` writes into its skills dir
	Consult  bool     // a fallback CLI for consult when the harness's own is missing
	Tier     string   // its name as smithy harness detects it
	ACP      []string // its Agent Client Protocol command, when it speaks ACP
	Models   []string // the command that lists its models, when it has one
	Login    []string // the interactive command that signs in
	SignedIn []string // the command that says whether it is signed in: exit 0 when it is, "not logged in" when not
	Browser  bool     // Login needs no terminal: it opens the browser and waits for it
	PoolEnv  string   // the env var that points a pool account at its config dir; "" when no pool

	// The ladder: the best rung smithy drives the harness on, and only the fields that differ
	// between harnesses on it. Empty fields mean the harness has none (or smithy builds it in code).
	Rung       string
	Headless   []string
	JSONFlag   []string
	Resume     []string // the arguments that continue one of its sessions, {id} for the session
	HasSession []string // the arguments that fail when it has no session {id}, for one that opens an empty session instead of saying so
	SessionKey string   // the field of its JSON output that names the session
	SessionSum bool     // its cost is the whole session's so far, not the turn's
	Hooks      string
}

const (
	RungACP      = "acp"
	RungHeadless = "headless"
	RungPTY      = "pty"
)

// HookClaude is the settings-file hook format Claude Code and Qwen Code share.
const HookClaude = "claude"

// Known lists every agent CLI in pick order: the first installed one runs when AGENT_CLI and
// AGENT_CMD are unset.
var Known = []Agent{
	{Name: "claude", Rung: RungHeadless, Display: "Claude Code", Bin: "claude", Install: "curl -fsSL https://claude.ai/install.sh | bash", Npm: "@anthropic-ai/claude-code", Builds: true, Mise: "claude", Brew: "--cask claude-code", Windows: "irm https://claude.ai/install.ps1 | iex", Effort: true, Skills: true, Consult: true,
		Tier: "claude-cli", JSONFlag: []string{"--output-format", "json"}, Resume: []string{"--resume", "{id}"}, SessionKey: "session_id", SessionSum: true, Hooks: HookClaude, Login: []string{"claude", "auth", "login"}, SignedIn: []string{"claude", "auth", "status"}, Browser: true, PoolEnv: "CLAUDE_CONFIG_DIR"},
	{Name: "codex", Rung: RungHeadless, Display: "Codex", Bin: "codex", Install: "curl -fsSL https://chatgpt.com/codex/install.sh | sh", Npm: "@openai/codex", Mise: "codex", Brew: "--cask codex", Windows: "irm https://chatgpt.com/codex/install.ps1 | iex", Effort: true, Skills: true, Consult: true,
		Tier: "codex", JSONFlag: []string{"--json"}, Resume: []string{"resume", "{id}"}, SessionKey: "thread_id", Login: []string{"codex", "login"}, SignedIn: []string{"codex", "login", "status"}, Browser: true, PoolEnv: "CODEX_HOME"},
	{Name: "opencode", Rung: RungACP, Display: "OpenCode", Bin: "opencode", Install: "curl -fsSL https://opencode.ai/install | bash", Npm: "@opencode/cli", Builds: true, Mise: "opencode", Brew: "opencode", Windows: "npm install -g @opencode/cli", Skills: true, Consult: true,
		Tier: "opencode", Resume: []string{"--session", "{id}"}, HasSession: []string{"session", "export", "--standalone", "{id}"}, SessionKey: "sessionID", ACP: []string{"opencode", "acp"}, Models: []string{"opencode", "models", "--standalone"},
		Login: []string{"opencode", "auth", "login", "--standalone"}, PoolEnv: "XDG_DATA_HOME"},
	{Name: "agy", Rung: RungACP, Display: "Antigravity", Bin: "agy", Install: "curl -fsSL https://antigravity.google/cli/install.sh | bash", Mise: "agy", Brew: "--cask antigravity-cli", Skills: true, Consult: true,
		Tier: "agy", ACP: []string{"agy", "acp"}, Models: []string{"agy", "models"}},
	{Name: "copilot", Rung: RungACP, Display: "Copilot", Bin: "copilot", Install: "curl -fsSL https://gh.io/copilot-install | bash", Npm: "@github/copilot", Mise: "copilot", Brew: "--cask copilot-cli", Windows: "npm install -g @github/copilot", Skills: true, Consult: true,
		Tier: "copilot", ACP: []string{"copilot", "--acp"}, Login: []string{"copilot"}, PoolEnv: "COPILOT_HOME"},
	{Name: "grok", Rung: RungACP, Display: "Grok", Bin: "grok", Install: "curl -fsSL https://x.ai/cli/install.sh | bash", Mise: "grok", Skills: true, Consult: true,
		Tier: "grok", ACP: []string{"grok", "agent", "stdio"}, Login: []string{"grok"}, PoolEnv: "GROK_HOME"},
	{Name: "cursor", Rung: RungHeadless, Display: "Cursor", Bin: "cursor-agent", Install: "curl https://cursor.com/install -fsS | bash", Brew: "--cask cursor-cli", Skills: true,
		Tier: "cursor", Models: []string{"cursor-agent", "models"}, Login: []string{"cursor-agent", "login"}, PoolEnv: "CURSOR_CONFIG_DIR"},
	{Name: "pi", Rung: RungHeadless, Display: "Pi", Bin: "pi", Install: "npm install -g @earendil-works/pi-coding-agent", Mise: "pi", Brew: "pi-coding-agent", Skills: true, Consult: true,
		Tier: "pi", Login: []string{"pi"}, PoolEnv: "PI_CODING_AGENT_DIR"},
	{Name: "dsh", Rung: RungHeadless, Display: "dsh", Bin: "dsh", Install: "see github.com/deepseek-ai/dsh-superagent-prototype", Skills: true, Consult: true,
		Tier: "dsh", Login: []string{"dsh"}, PoolEnv: "DSH_HOME"},
	{Name: "qwen", Rung: RungACP, Display: "Qwen Code", Bin: "qwen", Install: "npm install -g @qwen-code/qwen-code", Brew: "qwen-code",
		Tier: "qwen", ACP: []string{"qwen", "--acp"}, Headless: []string{"qwen", "--yolo", "-p"},
		JSONFlag: []string{"--output-format", "json"}},
	{Name: "freehand", Rung: RungACP, Display: "FreeHand", Bin: "freehand", Install: "uv tool install freehand-ai",
		Tier: "freehand", ACP: []string{"freehand", "acp"}, Headless: []string{"freehand", "-p"}, JSONFlag: []string{"--json"}},
}

// InstallOn is the command that installs it on goos.
func (a Agent) InstallOn(goos string) string {
	if goos == "windows" && a.Windows != "" {
		return a.Windows
	}
	return a.Install
}

// Lookup is the Known entry named name.
func Lookup(name string) (Agent, bool) {
	for _, a := range Known {
		if a.Name == name {
			return a, true
		}
	}
	return Agent{}, false
}

// Names lists, in Known order, the names of the agents keep accepts (all when keep is nil).
func Names(keep func(Agent) bool) []string {
	var out []string
	for _, a := range Known {
		if keep == nil || keep(a) {
			out = append(out, a.Name)
		}
	}
	return out
}
