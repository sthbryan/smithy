# The other parts

## Give an agent a key (Stripe, Linear, any API)

The agent uses the key without seeing it. Never take a key in the chat.

1. The person stores it, on the computer where Smithy runs, in one of two places:
   - the web: Settings > Keys > Add a key; for a service that is not listed, **Other** and a name such as `stripe`. Not from a phone;
   - their own terminal: `smithy auth set stripe`, then paste it (it does not show).
   Suggest a restricted or read-only key when the service has them.
2. Say where it may go. There is no page for this; you may run it once they agree:
   `smithy auth bind stripe api.stripe.com --prefix Bearer`. Without methods it only reads (GET, HEAD). `--prefix` is the word before
   the key; for a header of its own, `--header X-Api-Key`.
3. To let it write too, name the methods: `smithy auth bind stripe api.stripe.com GET,POST`. Or keep reading only and
   run `smithy auth ask stripe on`: every write then waits for the person, who approves in the terminal or a chat app, not on the web.
4. An agent inside Smithy calls the tool `secret_call` with the name, the method and the path:
   `secret` stripe, `path` /v1/customers?limit=100. An agent elsewhere has no such tool: do it in a Smithy session.

`smithy auth list` shows the names and hosts, never the keys. `smithy auth remove stripe` deletes one.
Model providers (`anthropic`, `openai`, `openrouter`, `deepseek`, `gemini`), `linear`, `discord`, `slack` and `telegram` need only step 1.

## Apps

Mail, calendars, documents and about a thousand more, through Composio (optional; the data goes through them). On the web: **Apps**,
paste a Composio key, pick an app, sign in, then choose who may use it: until then nobody can. It asks before an
action that changes something. Agents then have the tools `apps_search` and `apps_run`. GitHub, Linear and the chat apps are built in.

## Artifacts

A page (a report, a chart, a mockup) served by Smithy at a link of its own. The skill **pages** says how to make a good one.
- Inside Smithy: the tool `artifact`. Elsewhere: `smithy artifact add report.html --title "Q3 report"` (a file, a folder with an
  `index.html`, or `-` for stdin). Give the link it prints.
- To change it: `smithy artifact add report.html --id <id>`; the link stays. `smithy artifact list`, `smithy artifact open`, `smithy artifact rm <id>`.
- It is private: the link works for who reaches this Smithy, while the daemon runs. It is not published on the internet.
- The page cannot keep data or fetch other sites: put the data inside. Off with `artifacts.enabled`.

## Sessions and models

- Start one: Home > Coding session, `/new` in the terminal, or `smithy run "<what to do>" --dir <folder>`.
- Continue one started in the agent's own CLI: `smithy migrate from`, or `/import`.
- Stop: `esc` or the stop button. A message after it goes on with the same conversation.
- Which agent and model: the button at the message box, `/model`, or say it to a bot ("go on with Opus"). For all new ones:
  Settings > Models. Agents to install or sign in to: the Agents page.
- `smithy onboard` finds the models and proposes the roster (cheap to top, and what each may do); only the person runs it.
- Usage and limits: the Usage page or `/usage`.

## Memory

Short facts every agent gets: about the person (everywhere) and about a project. "Remember that…" in any conversation is enough.
- `smithy memory list`, `smithy memory search "<words>"`, `smithy memory add "<fact>" --scope user`, `smithy memory forget <id>`.
- What an agent saves about the person waits for their yes: Memory page, or `smithy memory approve <id>`.
- Rules of a repo go in its AGENTS.md, not here. Name, language and tone: Settings > You (`you.name`, `you.language`).

## Board, plans and unattended work

- The Board page shows the task files of the repos by status. `smithy tasks board --all` prints them.
- `smithy board add "Fix login"` writes to the built-in tracker, for who has no Linear or GitHub issues; `smithy board list`.
- `smithy auto on` builds approved issues without anybody there. It spends money and reads text from outside: explain that and let
  them turn it on. `smithy auto status`, `smithy auto off`.
- `smithy tend watch` looks after open pull requests, `smithy tend fix` also repairs them, `smithy tend off` stops.

## Workflows

Steps in a JSON file: commands, agents, conditions, questions. For one prompt on time, a routine is simpler (`references/bots.md`).
- `smithy workflow example` adds some to read; `smithy workflow list`, `smithy workflow show <name>`, `smithy workflow validate <file>`.
- `smithy workflow add <file>` installs one, `smithy run <name>` runs it, `smithy cron add nightly --workflow <name> --when "daily at 9:00"` and
  `smithy cron enable nightly` put it on time. On the web: Automations.

## Settings

- The person: Settings on the web, `/config` in the terminal. You: `smithy config list` (long: filter it), `smithy config get <key>`,
  `smithy config set <key> <value>`, `smithy config unset <key>`; `--repo` for one repo only. `smithy guide settings` has the rules.
- Inside Smithy: the tools `config_get` and `config_set`. The second refuses what decides access, spending and limits: that is the
  person's to change.
- How long the daemon stays: `daemon.mode` (`linger` some minutes, `persistent` until `smithy stop`).
- Notices: `notify.kinds` which, `notify.mute` what stays quiet, `ui.sounds` the sounds.
- Fewer, longer tool programs instead of many calls: `agent.code_mode` gives agents the tool `run_code`. Off by default.
