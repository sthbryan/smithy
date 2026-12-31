# Changelog

One version for the whole repo, tagged `vX.Y.Z` (semver). Every change is a fragment in `changes/`
(see `changes/README.md`) that the release compiles into the version section; nobody edits
**Unreleased** by hand. Each version opens with short,
plain notes for people (`### Highlights`, `### New`, `### Fixed`): what changed for them, in a
sentence each. The technical bullets go under `### Details`. The GitHub release shows only the
part above `### Details`. A version heading may end in a topic (`## vX.Y.Z — YYYY-MM-DD — Optimization
update`); the release is then titled `vX.Y.Z: <topic>`.

Older versions: [docs/changelogs/archive.md](docs/changelogs/archive.md).

## Unreleased

## v0.33.0 — 2026-12-31 — Bot mode

### Highlights

- **Bots.** A bot has a name, a face and its own instructions, and it is who you write to. Ask for something and it builds it on a branch, shows it and merges it, or asks you first. It answers in smithy, Discord, Slack or Telegram, can work by itself at the times you say, and asks other bots and sessions for help.
- **A new web and desktop app.** Your bots and the sessions that move stand on top, and every page is rebuilt, in light and dark, on the desktop and the phone. The home has moving dots, and paintings in the desktop app. Choose a simple home if you want one list of what needs you.
- **One thing to install.** The desktop app brings smithy with it. In a terminal the installer needs no `gh` and no variables. The first time, smithy says what it is and leaves you with a bot, an agent and a project. Each step can be skipped.
- **Change the agent in the middle of a conversation.** When one runs out of quota, pick another and it goes on with everything said so far.
- **Your apps.** Bots can use your mail, calendar, documents and other apps through Composio. You choose which bots use each one, and smithy asks before an action changes something.
- **Artifacts.** Ask any agent for a report, a chart or a mockup and it opens inside smithy, at a link of its own.
- **Specs before a build.** Move an issue to a status you choose and an agent writes the spec. Approve it and it is built.
- **Your rules as checks.** `smithy rules` finds the rules in `AGENTS.md` and `CLAUDE.md` that a command can check and, on your yes, opens a PR that adds them to CI or a hook.
- **Always on, in Docker.** An image with the agents and the tools they need, and a guide from a new Discord bot to a merged pull request.
- **Uninstall.** Settings > Uninstall, or `smithy uninstall`, takes smithy off your computer. Keep your bots, chats and keys, or remove everything.
- **Updating?** Run `smithy` once after `smithy update` so the new version takes over. 0.32 cannot open the new database: copy `~/.smithy/smithy.db` first if you may go back. If you come from 0.31 or older, or never opened the roster, run `smithy onboard` to set your models.

### New

- **Turn the rules you give agents into checks.** `smithy rules` lists the rules in `AGENTS.md` and `CLAUDE.md` that a command can check, and why the others can't. On your yes it opens a PR with a CI workflow, a pre-push hook or both.
- Start work by moving a card: with `auto.statuses` set (for example `Approved`), a Linear issue
  moved to that status is queued without needing the `auto` label. Move it back there after it is
  done or blocked and it runs again.
- One bot can now serve as many chat channels as you like, on several Discord servers too: some only for alerts, some where a message starts a conversation.
- Ask for a spec before a build: move an issue to a status you choose (say Accepted) and an agent writes the spec below your text; edit it, and move it to Approved to build it.
- **Several bots per chat app.** Give each client or project its own Telegram, Slack or Discord bot. Put two in one channel and only the one you mention answers.
- **Chat channels without editing a file.** Add, edit, test and remove them in `/channels` or in Settings → Channels on the web. Changes count without a restart.
- Ask any agent for an artifact (a report, a chart, a mockup) and it opens at a link of its own, whatever the model: Codex, DeepSeek, Claude or another. No more HTML files left in your project.
- **Approve a call with a stored key from where you are.** When an agent wants to write with a key you set to ask, answer in the TUI or tap a button in Telegram, Slack or Discord.
- **Everyone can talk**: bots and coding sessions of one project see, read and write to each other. Ask a bot how the session on the login is going, or have a coding session ask the reviewer.
- Bots can use your mail, calendar, documents and about a thousand other apps through Composio. You choose which bots use each one, and smithy asks you before an action changes something.
- A bot is now a file. Write `~/.smithy/bots/<name>.md` with its instructions and, if you want, its model or role, skills and autonomy, and name it in a channel's `as`. The bot `smithy` comes built in, and a file of yours replaces it.
- In a chat, smithy merges what it built by itself in auto mode, or asks with a button in manual. Either way it checks the pull request first and never merges one with a failed or unfinished check.
- **Talk with smithy in a chat, and it builds.** Every message in a chat channel opens a thread, and the thread is one conversation that keeps what was said. Ask for something and smithy builds it on a branch, shows it and merges it, or asks you first.
- The TUI has your bots next to your sessions: `tab` goes from one to the other. Each bot shows whether it needs you, what it said last and how much of it is new, and `enter` talks with it.
- smithy marks each chat message with a reaction, so you know which one it is answering: ⚪ waiting, 🔵 being worked on, ✅ answered, 🔴 failed. Telegram only lets bots use some emoji, so there they are 👀, ✍, 👍 and 👎. No model is involved.
- Ask for something in a chat and smithy builds it there, on a branch with a pull request.
- A chat now keeps one session of its agent from message to message, instead of starting a new one each time with the whole conversation pasted in. Measured with Claude Code on a short conversation, a follow-up message wrote about 35 tokens to the cache instead of about 6,700.
- The libraries, the desktop shell and the Docker image smithy is built on are updated to current stable releases.
- Installing smithy and its skills needs no network once you have the app or the archive: the skills come with it.
- The desktop app is all you need to install. It brings smithy with it: press "Use smithy on this computer" and it is set up, started and open.
- Installing smithy needs nothing else and asks for nothing: no `gh`, no variable to set, and `smithy` works in the next terminal you open.
- The first time you open smithy it says what it is and how it works, and leaves you ready to write: a bot of your own, your name and how to talk to you, an agent installed and signed in, your project, and a chat app if you want one. Each step has a Skip, and there is one Skip all. The web app, the desktop app and the terminal walk the same steps.
- A chat says what runs now, not the last thing that ended, and it keeps your place: nothing jumps while an answer grows or when it ends.
- Any bot can do something by itself, also without a chat app: it answers in smithy.
- smithy asks what to call you, how to talk to you and what you work on, once and each one optional, and every agent and bot follows it.
- Plans say why they exist, open the conversation they came from, and start a task that is ready.
- Stats count the last 24 hours, 7 days or 30 days, whichever you choose.
- **A simple home**: one list of what needs you, what finished, what works and what rests, with your bots and coding sessions together. Answer, reply, try again or mark as seen right there. Choose it in Settings, Appearance, or in the menu of everything else. The home you have today stays the default.
- Smaller install: the helper that talks to model APIs takes 12 MB instead of 38 MB on disk (4 MB instead of 10 MB to download) and starts faster.
- **Change the agent in the middle of a conversation**: when one runs out of quota, pick another by the message box and it goes on with everything said so far. It works in coding sessions and in talks with bots.
- Settings > Uninstall takes smithy off your computer: the programs, the command, the background service, the skills and the desktop app. Keep your bots, chats and keys for the next time, or remove everything.
- `smithy rules [--json]` reads six kinds of rule: tests, lint, type check, files nobody may edit, allowed dependencies and signed commits. `--ci` and `--hook` show the files and ask; `--only` picks rules ([docs](docs/settings.md#repo-rules-as-checks)).
- `auto.statuses`: status names that opt an issue in, next to the label and `auto.mode all`; any one
  is enough. Editable in the TUI and web settings; off by default.
- `smithy doctor` warns when a status in `auto.statuses` does not exist in a Linear team.
- `connect.channels`: a list of chat channels, each with its own name, mode (`notify`, `chat`), trigger (every message, or only `#smithy`, `smithy:` or a mention), project, allowed users, alert kinds and prompt.
- `/channels` and Settings → Channels list every channel with what it does, and send a test message to one or to all.
- With the spec step on, moving an issue a bot made to one of `auto.spec_statuses` gets its spec with no label to remove.
- Notifications tell when a spec is written or given up, with the issue's link.
- Settings `auto.spec_statuses` (statuses that ask for a spec) and `auto.spec_review_status` (where the issue goes once it is written), in the TUI and web settings; unset, approval builds directly as before.
- `smithy board set <id> --status <name>` gives a local board task a status, so the spec step works without Linear.
- `smithy auto status`, the serve view and `smithy stats` show specs apart from the build queue.
- Run smithy all the time in Docker: a compose file, and a guide for Discord and Linear (`docs/docker.md`).
- Build the Docker image from a checkout with `SMITHY_SOURCE=checkout`, to test or to run a branch.
- The Docker guide goes from a new Discord bot to a merged pull request: chat, issues in Linear, specs and approvals.
- A channel can name its `bot`. Its token goes in the channel form or in `smithy auth set telegram:<bot>` (also `discord:`, `slack:` and `slack_app:`).
- A bot whose token is missing or refused turns off only its own channels, and each says why.
- `connect.<app>.notify none` turns off an app's alerts without handing them to its chat channel.
- Artifacts: agents publish pages, the Artifacts page and `/artifacts` in the TUI list, open and delete them, and a change keeps the link. `smithy artifact add|open|list|rm` does it for agents smithy did not start. Turn it off with `artifacts.enabled`.
- In a repo with no AGENTS.md or CLAUDE.md, `smithy stack` says so, and the agent offers once to write a short one.
- The question names the method, host, path, key, body size, who asks and when it lapses. It never shows the key or the body, and a cut path says so.
- An answer in one place closes the question everywhere. A second, late or made-up answer does nothing, and `smithy proxy approve|deny` says so and exits 1.
- One setting lets every agent run without permission checks, whatever the harness: `agent.permissions` set to `bypass`. The Docker image starts with it, so a worker no longer stops because a command was not on a list. On your own computer nothing changes unless you set it.
- For another project, or between a chat channel and your own conversations, smithy asks you first, once, with a button.
- Apps also work with a personal Composio key (`ck_`, the plan "For You"). Paste it like the key of a project: smithy sees which one it is.
- When Composio does not say whether an action only reads, the question has a third answer, "always allow". The app's settings list the actions you allowed and take them back.
- A bot comes back by itself: to merge when the checks end, to answer a review, or tomorrow at nine to see whether it worked. It goes on in the same conversation and posts nothing when there is nothing to tell.
- Routines can start when something happens: a pull request is opened, its checks fail, an issue gets a label, or Dependabot reports a vulnerability.
- A bot in auto mode turns its own routines on and tells you, up to five in a channel. In manual mode you still press the button.
- Bots ask each other. The answer comes back to the bot that asked, and you can read the conversation in the web app.
- The Bots page shows when a bot comes back, and cancels it.
- Choose the agent, model and effort a bot starts with before your first message to it, on the home. It holds for that conversation; to change it for good, edit the bot.
- The home also shows, and changes, what an open conversation with a bot runs on.
- The web app creates a bot from a short form: its name, what it is for, what it does, whether it merges by itself, and where it answers. That is only the app, a channel you have, or a new one on Discord, Slack or Telegram.
- Ask a bot in a chat for a new bot, or let it propose one. A button shows what it is for, where it answers and whether it merges by itself, and only your press creates it.
- The new bot can take a channel you have or get a new one, on Discord, Slack or Telegram. Without the permission for that, the bot is created anyway and the chat says which one is missing.
- One topic of a Telegram group can be a channel with a bot of its own.
- Auto and manual mode, from the chat: say "work in auto mode" and confirm it with the button. In auto mode (`auto.merge main`) the bot merges its own pull requests once their checks pass.
- Ask a bot to write something down for later and it creates an issue in Linear, or on smithy's board, with the new tool `issue`. It waits for a person.
- Routines: ask a bot for something regular ("every weekday at nine, tell me what merged") and turn it on with a button. Each run answers in a thread of its own, or posts nothing when there is nothing to tell. `smithy cron add` takes `--channel`, `--as` and `--tz`.
- Talk to a bot in the web and desktop app, with no chat app: pick it in the row at the top, or in "To" on the home screen, and write. That row shows as many bots as fit, the ones that need you or work first, and the Bots page has them all with a search.
- Beside the conversation: the bot's routines, its other conversations, where it answers and its instructions. `/bots` shows them in the TUI. Each bot has a face, from its name or from `face` in its file.
- A new home screen: one box that writes to a coding session or to a bot, what waits on you, with its buttons, and what was worked on last.
- `ideas` comes with smithy for a bot to start from: it turns loose ideas into issues. Name it in a channel's `as`, or make one like it.
- A chat session tells when its context passes 50% and 80%, when it was compacted, when a usage limit stops it and why a turn failed. Discord and Telegram show that smithy is writing.
- The page a bot starts on looks like the chat it becomes: the same column, and the message box in the same place. There you also choose the agent, model and effort before your first message.
- The way back on every page is a button with its own ground, as strong as the title beside it.
- Speed reads `142.4 tok/s`, and the line under an answer is `Haiku 5.5 · 7.7s · 142.4 tok/s · Just now`.
- A bot's page starts with your last conversations with it, also the ones another bot started. In a chat, a button beside the split view lists them, with "New topic".
- A bot can have several conversations with another one and pick one by its title, or open a new one with a title. The tools `send` and `bot` take it as `topic`.
- A link to an artifact in a chat opens it in Smithy, and Back returns to the chat. It went to the browser, which its page still offers.
- Name several bots with `@` in one conversation and the bot you talk with asks each of them. Every side reads by name in the TUI, without the words smithy adds for the agents.
- A program that an agent runs with `run_code` and that stops now says in which line, what it had already done, and how the call that failed goes.
- A search in your apps gives the best action with everything and the others in one line each, about a third of the text for Gmail. A call with wrong arguments says so before you are asked to allow it.
- In the calm view the bots and sessions at work stand at the foot of the window, each with its name and what it does now. They come up when they start, and go down when they finish. Those that need you are always the first, the longest wait before, and `+N` counts those that do not fit.
- The Docker image has the [Design Atlas](https://atlas.justcallmebryan.com) skills and a headless Chromium, so agents can design an interface and look at it. `DESIGN_ATLAS=` builds a smaller image without them.
- Unattended Claude Code workers may use installed skills and run their Node scripts.
- The Docker image has Bun, and `NPM_TOOLS` and `APT_TOOLS` add what your projects need to build and test. Agents cannot install Debian packages, so an issue in a repo with another stack used to end up blocked.
- When smithy on your computer is newer than the desktop app and no newer app is out, the app says so and gives you a way on: open smithy in the browser, or put the app's own version back on this computer. It offers the second only when that version can read your chats and keys.
- The full screen view shows the place you open it from: a bot's own light from its chat or its page, the forge from a coding session. Its clock is larger, and nothing in it gets selected by mistake.
- A bot you have not written to yet has its light too.
- The first screen of the desktop app has the light of the bots above and the forge below. The button you point at calls one of them, and while smithy is being set up the mark calls both.
- The dots behind the home have eight drawings: Lamps, Tide, Contour, Ripples, Stars, Rain, Sun and Weave. Settings, Appearance shows them all, moving.
- The dots tell you who you are writing to: a bot's come from above, and a coding session's from below.
- The dots and the images can change each time you open the home, every 10 minutes, every hour or every day, or you can keep the one you like. The corner of the home has the next one and a pin to keep it.
- The app's first screen asks where smithy should run: on this computer, or on another one with a pair link or an address.
- When smithy on this computer is older than the app, one button updates it, also when it came from Homebrew. If sessions are working, it asks first. When that older one is not running, the app offers the update instead of starting it, and shows the command for doing it yourself.
- Settings > Servers in the app can start smithy on this computer, not only stop it.
- `smithy setup machine` installs the smithy you run it from, with no download: the command, PATH, the daemon and the skills. The desktop app uses it.
- `smithy web`, `smithy pair`, `smithy attach`, `smithy run` and `smithy cron run` start the daemon when none runs.
- The installer adds `smithy` to your PATH (on a terminal it asks, and Enter means yes) and ends by saying what to do next.
- Your first bot is yours: the welcome asks for its name and shows its face, which changes as you type and as often as you want. From then on it is who speaks, in the web app, the desktop app and the terminal. A new install no longer starts with two bots nobody chose; skip the step and there is one, `smithy`. An install from before keeps its bots, channels and routines as they were.
- "New bot" can start from a bot that comes with smithy: `ideas`, which turns loose ideas into issues, or `smithy`. The new one learns what they learn with each update.
- The main bot, who answers where a channel or a routine names none, can be any of yours: "Make it the main bot" in its page, or `smithy config set bots.main <name>`.
- The welcome shows the agents it found on your computer first, and then the ones you can add. With none it says that it needs at least one. It opens the browser to sign in to Claude Code or Codex, and sees on its own when you are done.
- smithy installs an agent with what you already use: mise, Homebrew, pnpm or npm, in that order, and its maker's script when there is none of them. It shows the exact command and lets you choose another way. Antigravity, Copilot, Cursor, Grok, Pi and Qwen Code install with a button too.
- "New folder", where you choose the folder of a project, makes one and adds it, in the web app and in the terminal (`n`). It starts with an empty first commit, so what an agent does in it shows from the first message.
- Settings, You opens the welcome again, and so does `smithy welcome`. Somebody who already has projects or sessions is asked their name at most.
- On another machine or in a container the welcome says where smithy runs, and not "this computer".
- smithy starts faster and its program takes 14 % less disk. Commands that read your settings in a repo take half the time.
- A long chat in the web stays smooth while an answer streams in: it no longer holds the page, on a slow computer either.
- Long chats in the terminal draw faster.
- Say in a chat which model does the work, in your own words: "go on with Opus 5.6", "use OpenCode with DeepSeek Flash 4.1 from now on". smithy finds it among the models of the agents on this machine, and asks when none or several fit.
- A conversation can go on with another model or another agent, in the same thread and knowing what was said.
- A new web and desktop app. Your bots and the sessions that move stand in a row at the top, each with its own face or mark, and you write to any of them from the same place. Every page has one width, one kind of list and one way to answer, in light and dark, on the desktop and the phone.
- Every bot has a face of its own, put together from 30 shapes, 30 colours and the rest of its features. `face:` in a bot file takes the parts; the eight names it took before still work.
- The home stands on moving dots in the colours of the bot you are writing to. The desktop app starts with its paintings, now lit as if by a fire. A switch at the bottom of the home changes it or turns it off.
- Beside a coding chat a forge burns: it rises while somebody works, throws sparks at each step and goes down to low flames after. A bot's chat has a light of its own, in the colours of its face, that falls from its place in the row. Both can be put out, and the forge can fill the screen. In the welcome your first bot brings its light with it.
- Notices pile at the top instead of covering each other. Those about a bot come out of its place in the row.
- When the machine does not answer, the app says so where you are, keeps what you wrote and tries again by itself or when you ask.
- Search (⌘K or Ctrl+K) finds bots, sessions, pages, settings and commands by any of their words.
- The web app's Automations, Memory, Bench, Stats, Usage and Agents pages are rebuilt in the new look. A forgotten or rejected memory can be restored.
- The working line names the command or file of the call that runs, in the web and in the terminal, and a step that runs or was stopped says so.
- Steps of Codex show in the chat, as those of the other agents do.
- Each chat opens where you left it. A button takes you to the newest message whenever there is something below.
- What you send while it works waits under the answer and says when it is read. If you stop, it comes back to the box.
- ↑ and ↓ in an empty box go through the messages you sent.
- A chat can start with an image: paste, drop or pick it on the home or on a bot's page, from your phone too.
- A long history opens about three times faster, and far faster from a phone away from home: what travels is about a tenth of what it was.
- A bot's page offers **Give it something to do by itself**, which opens the automation form for that bot.
- A workflow can be deleted from Automations. Its past runs stay, and one that a routine runs is kept until that routine goes.
- Sessions show how many are working and how many need you on their tabs.
- Usage says what was spent in the last 7 and 30 days beside today.
- Each bot shows how many messages it has for you that you have not read, and a tap takes you to the newest. Opening a chat marks what it said as read.
- Four ways of being talked to, each with a sample: short and direct, warm, explains the why, challenges me. Or say it in your own words.
- Say "call me Sam" or "be shorter" in any conversation, here or in Discord, Slack or Telegram, and it is saved for all of them.
- In a channel of several people each one has their own name and way of being talked to.
- Settings has a section You, to change it, to see what smithy knows of the people in your channels, and to delete it. A change applies from your next message.
- The Skills page shows smithy's skills, yours and your projects', what each does and how often it was used. A switch leaves one out of the sessions smithy starts, without touching its file.
- The Tools page lists every tool your agents get, from smithy and from your MCP servers, with its calls and failures over 7 and 30 days, and a switch for each.
- A plan shows the first paragraph of its spec as its reason, in the list and on its page.
- **Open the conversation** on a plan goes to the bot or session it was made in. Plans kept outside the repo remember it from now on; older ones do not have it.
- **Start** on a plan's task opens a new session with the task written, as on the Board. A task that cannot start says which one it waits for, on both pages.
- Stats have a switch for 24 hours, 7 days and 30 days. Every number follows it or says what it covers, days begin at midnight where you are, and a line says so when the record starts later than the period. The choice is kept, and Usage opens on the same one.
- `/stats` in the terminal counts the same periods: press `p`.
- Background runs have a list of their own on Sessions, with their real state and the first line of what they were asked as their name. They no longer fill the code list and Recent.
- The line under a working chat says what the agent does, such as "Reading README.md", and tools from any MCP server have a readable name.
- The full screen shows a question in a large card with its answers always in view, also on a phone.
- Recent shows one row for each bot, with the last thing said.
- The chat shows the model Claude Code reports when you did not pick one, and Context lists its parts even when the size of the window is not known.
- The models and services have their own marks: Pi, Qwen, DeepSeek, Anthropic, OpenAI, Gemini, Ollama and OpenRouter, on the Agents and Keys pages and wherever a session shows its agent.
- Appearance has a switch for faces that move, kept on each device.
- When nothing is wrong, Tools says how many calls failed and how many tools nobody used.
- Start on a task of the Board opens a new session with the project chosen and the task written for you. The card moves to Now when the session is made.
- Usage shows what each hour of today cost, by agent, and a square for each day of the last 26 weeks, which was in Stats before.
- An automation picks its agent and model from a list.
- A new session gets a short title from its first message: "hola" is "Saludo", "quiero que hagamos una web" is "Nueva web". A cheap model of the session's own agent gives it. Turn it off in Settings, Sessions, Name new sessions (`session.names`).
- You can archive a bot: it leaves the bar and stops its routines, and it waits in Bots, where you bring it back or delete it for good. The apps you gave it have to be given again.
- Settings has a Safety page: what agents may do, which commands and sites need your answer, and the sandbox for unattended work, before spread over three pages.
- A row of the simple home opens to the last answer, who it talks with and a field to write to it. What you leave half written waits there and in the chat.
- With more bots than fit on top, `+N` opens the rest in a list with a search, right there. Before, it took you to another page.
- The skills know routines and bots: ask any agent for something regular, or for a bot, and it sets it up in smithy.
- The web and desktop app play a short, quiet sound when something needs you, finishes or fails, and when a bot answers. Settings turns off all of them or one kind, and sets the volume.
- Claude Code's answers show while they are written, in a coding session and in a talk with a bot. They came whole at the end.
- A talk with a bot can move to another project: choose it by the message box, or ask the bot.
- A turn that failed offers **Change agent** next to **Try again**.
- The message box shows how fast the answers come, as `52 tok/s`: the answer that is coming, or the last one.
- A message one agent sends another shows in the chat as "To hola", with the other one's face, and opens to what it says. What it gets back shows as "From hola" in the same way. They were steps like any other tool.
- A right click on a bot or a session in the bar shows what you can do with it: open it, start a new topic, edit it, pause its routines, stop it or archive it. In the Mac app it works on any link to one, and the system's menu is left to text fields and selected text.
- The Bots page lists the archived bots, to bring one back or delete it for good.
- When somebody finishes while you are in the calm view, it shows what they said last with the reply under it. You had to leave to know what to answer.
- The Docker image includes [mise](https://mise.jdx.dev): `mise use -g go` puts a tool your projects need in place, and the `tools` volume keeps it.
- Deleting a bot says what goes and what stays, and asks for its name, which one press copies. Removing smithy with everything has the same button.
- Settings > Uninstall lists what goes, with sizes, and what stays, with the command for what Homebrew or apt installed. It says first when sessions are working, and removing everything asks you to type a word.
- `smithy uninstall` also removes the desktop app, its caches, smithy's block in your agents' instruction files and the tools smithy downloaded. With `--purge` the app's settings go too.
- `smithy uninstall --stop-serve` turns off the `tailscale serve` that leads to smithy. Without it, it only tells you.
- The conversation in the web app has a new look: one box to write in, with the question an agent asks inside it, one step at a time, and a line that says whether what you type is the answer or a new message.
- The panel beside a chat holds its changes, steps, team, links and context. For a bot it also shows what it does, its other talks and what comes next, on every screen size.
- Two chats side by side keep their own menus, search and unsent text. Drag a session into the page to open it beside the other.
- Changes, commits and files open in one full view, on a phone too.
- `/compact` sums up the start of a chat, and a line says when that happens or when a session waits for a free place.
- `/chill` opens the calm view from any page.
- The browser stays signed in: close the tab or the browser and smithy opens again without a new link. Settings > Devices has Sign out, which works in every tab and stops that browser's notifications.

### Fixed

- The Docker image's published port serves only the Docker host itself: it is plain HTTP, so requests that come over a network are refused. The README says how to reach the daemon from another machine safely.
- `/server` works in a Slack channel; every message there looked like a thread reply.
- The Decisions page takes an answer in your own words, and a number key answers one question instead of every one on the page.
- A question keeps its lines in the web app and the TUI, and the TUI says when a short window cuts it.
- Opening an inbox entry that only has a link opens the link in the web app.
- A spec that fails says why, for example that the agent is not signed in.
- The weekly report and the event log show how pull requests of autonomous builds ended (merged, closed, changes requested).
- The Docker image installs the skills on its first start, and agent CLI logins survive re-creating the container.
- Agents no longer inherit the chat bots' tokens from the environment.
- Changing one setting keeps long numeric ids elsewhere in the config exact.
- With a custom `SMITHY_HOME`, smithy's tools inside Codex used `~/.smithy` for the board and memory instead.
- An ask from a chat session was never shown and could only time out; now it reaches you.
- An ask whose program ended no longer waits forever: it is denied at its deadline.
- A line in `events.jsonl`, which a worker may be able to write, no longer counts as an approval.
- OpenCode 2 ignored the rules smithy gives unattended and read-only runs, so it could run any command and read secret files. It gets them now in the form it reads.
- The OpenCode login and sessions are kept when the Docker container is re-created.
- The desktop app is called Smithy, with a capital S, in Applications, its menu, its window and its notices. An app that updates itself keeps the file name it had.
- Unattended workers may run `node --test`, `npm ci`, `npm run`, `cargo test`, `pytest`, `make test` and the other usual test, lint and lockfile install commands; before, only Go's and `npm test` were allowed and the issue ended up blocked.
- An issue's progress reaches Linear when its key is only in the daemon's environment (`LINEAR_API_KEY`): agents never get that key, so the daemon now sends their reports.
- The rule that smithy does not merge pull requests from forks had no effect: GitHub was never asked whether one was. It is now.
- What a bot says before and after using a tool no longer runs together in the chat.
- An issue moves to Done when its pull request is merged, not when it is ready. Until then it waits in the team's review status, or stays in progress when there is none.
- In Docker, smithy no longer takes a running process for a dead one when the clock of the machine is corrected.
- Try again, pressed while the blocked run is still ending, starts the task when it has ended.
- The lists of the web app (Decisions, Sessions, Projects, Plans, Automations, Memory) stand in one column in the middle instead of spreading to the edges.
- Decisions and Sessions show what there is in other projects when the current one has nothing, instead of an empty page.
- A question of a chat session (merge this?, which one?) is asked in its own thread. It went to the alerts channel when the bot had one.
- The simple home shows what your bots told each other as one conversation, in order and with who writes to whom, instead of the first message and the last one.
- A bot that only answered another bot no longer leaves "Nothing to tell." in the chat, on the home or in calm mode.
- The mark under the pointer fills a row of a card from edge to edge. It was a smaller box inside the card.
- A bot that writes again to another one without a title goes on in the last conversation they have. Each message opened a new one, so the other bot had forgotten the first.
- A conversation another bot started says who asked, as "asked by robert".
- A short result of a workflow's `code` step, such as `[1,2]` or `false`, could come back damaged.
- A routine's run that had ended showed as running in the TUI.
- An unattended worker can run the check it wrote in `.smelt/` (`node .smelt/check.mjs`), so it can look at its page in a browser; before, the issue ended up blocked and Try again blocked it once more. A check that can't run no longer stops the work: the pull request says what was not checked.
- The message of a blocked issue starts with a plain sentence: what is missing and what you can do.
- The calm view comes in with its light on. It went dark first, which looked like a flicker.
- The steps of an answer, and everything else that folds, open and close with their height in the Mac app too, and the arrow of each step says whether it is open.
- The dots behind the home leave the middle of the page dark, whatever the drawing.
- While a bot thinks, its face and the words beside it are level, and the light that crosses the words shows in every theme.
- In the simple home the row under the pointer lights whole. Only its corners did.
- "Faces move", off in Settings, came on again by itself when the list of bots loaded.
- Two messages in a row got their answers glued into one. Each message now gets its own.
- Answers keep their Markdown (bold, headings, code) in Discord, Slack and Telegram; the marks were shown as plain characters. A link shows its address.
- `smithy config set` keeps long ids exact: a Discord channel or user id no longer has its last digits changed.
- The Docker image installed an old OpenCode package that smithy could not start. It now installs `@opencode/cli`.
- In Docker, the web app follows what happens without a reload. The container's port refused its live channel, so the page said "reconnecting" and stayed as it was.
- The first run no longer jolts between "Use smithy on this computer" and the welcome. The logo stays in one place from the first screen to the welcome, the words fade one into the other, and the light behind no longer flares up and dies during a short setup.
- A list inside a window is no longer cut by the window's edge: it opens over it, and opens at what you had chosen.
- Choosing a model for a new bot shows its search and its effort, and the one in Settings shows its foot.
- Commands on the home stay inside a short window, and menus leave the same room everywhere.
- Windows line their foot up with their fields, help texts are one size, and an error in a window is red.
- A list of commits that could not be read says why, and a page that did not load has its own message.
- The skills were not installed on a computer without a connection to GitHub, or behind a proxy.
- "Update the app" ended in "No newer version of the app is out" and nothing else to do.
- "Update it for me" could bring back the same screen without a word when a development build was installed, or when the older smithy kept running. When it fails it now also shows the command to do it yourself.
- Updating smithy from the browser to a version newer than the page waited three minutes and called it a failure.
- The images behind the home change as smoothly as the dots: the change starts at once, one goes into the other, and pressing "next" many times never flashes, stops or ends on the wrong one.
- Going between Images, Dots and Off is smooth too. Before, what was there vanished at once.
- Every step of the welcome fits in the window of the app, and its buttons stay in view when a window is smaller.
- The forge beside a coding chat is as tall as a bot's light is long, and a bot's light comes in without a wave.
- The light of a bot turned black after its face passed through a colour with three tones, and faint sparks were black specks.
- The menu of all pages had Settings twice.
- A fine-grained GitHub token no longer hides whether the checks of a pull request passed. smithy goes by GitHub Actions and the commit statuses, and tells you when the checks of other apps could not be seen. A bot in auto mode then asks before it merges.
- With the images set to change, there is a new one each time you open the home, and not only when the app starts.
- On a phone the send button of a coding session was outside the box where you write.
- A long address no longer runs out of the inbox: text breaks inside its box, and a pull request shows as its repository and number. The buttons at the foot of a long menu stay in sight.
- A question without fixed answers asks for words in the inbox, on the home and on Decisions, instead of offering only yes and no.
- In full screen the forge burns calmly when nobody works, instead of going out, and says so when the machine does not answer.
- Installing and updating work again after the repo moved to `sthbryan/smithy`.
- The app told people without smithy to type a command they did not have.
- The app started an older smithy it found on the computer, which could fail with "smithy did not start" the first time you opened it.
- A slow first start no longer counts as a failure: the app says "Starting smithy" and waits for it while it is alive, instead of giving up after 10 seconds.
- If smithy is installed but does not start, the app shows why and can try again.
- What the app could not do while setting smithy up, such as adding it to PATH on Windows, is now said.
- An app update that finds nothing or fails says so. It used to keep spinning.
- The app finds smithy on Windows where the installer puts it.
- A machine whose old installer had turned `client.local_daemon` off could not open smithy. The setting is gone and ignored where it is still written.
- `smithy update` on a Homebrew copy says the `brew` command to run, and on the copy inside the desktop app, where the app updates itself. The web's "Update the daemon" says the same at once instead of waiting three minutes.
- After updating with `curl` or `brew upgrade`, `smithy` said "Update to continue: smithy stop, then smithy". It now restarts the daemon on the new version by itself, and asks first when work would stop.
- After an update, a daemon service, and on Linux a background daemon too, kept running the old version.
- A daemon started by the desktop app finds the agents your terminal finds.
- The installer no longer stops when `SHELL` is not set, when `gh` is signed out, or when a slow connection needs more than two minutes.
- The files an agent creates show in a session's Changes. Only changes to files git already knew did.
- Choosing the folder of a project no longer offers to add your whole home folder, or one above it.
- "Forget me" in Settings no longer says that your name goes only to the models: agents get it with your messages.
- Installing Claude Code, Codex or OpenCode from smithy works on a computer without Node: it uses mise, Homebrew or their makers' own installers. Copilot does too.
- An agent installed with mise, Homebrew on Linux, pnpm or npm is found even when smithy started without your shell's PATH, and one from mise works in a project whose `mise.toml` you have not trusted.
- `npm install -g` from smithy no longer fails where only root can write npm's global folder: it installs in `~/.local`.
- Pi installs from its new package. The old one is deprecated.
- In the welcome the main button is in the middle of the page at every width, and its arrow comes after the word.
- An agent install whose download failed was shown as done. It now fails, and says why.
- The Install button no longer shows on a paired device or on Windows, where it could not work.
- Listing OpenCode's models could start OpenCode's background service on the port your own OpenCode uses. smithy now asks for a private server.
- An agent installed from smithy gets smithy's skills too. Only the agents that were there when smithy was installed had them.
- A new install no longer opens on a "Serve stopped" notice: it is news only while auto mode is on.
- `smithy <url>` of another computer no longer calls it "this computer", nor offers your local folder as a project there.
- A window that closes by itself gives the keyboard focus back to what opened it.
- A pull request that Linear's GitHub integration already linked to its issue no longer makes smithy's report to Linear fail.
- The retry on a stronger model, and an issue approved again, go on in the same branch and worktree. They used to be refused, and started an agent for nothing up to three times.
- A task that needs a person (a denied command, a missing tool or key) is not tried again on a stronger model.
- A message sent while it works no longer takes the steps of the answer before it, and what the agent said between steps stays when the turn ends.
- Lists inside lists, numbers that go on after a break and narrow tables read as they were written.
- The composer travels from Home to a new chat without a blank page between them.
- On a phone a change shows its lines first; its files and commits open from one button. The side panel closes with Escape.
- A changed line that starts with `--` or `++` was missing from a change.
- Several questions answered at once show one per line, with your own words as you wrote them.
- A second tap on Send no longer stops the turn. A turn stopped before it answered says so.
- A picture you add shows whole. A message that is too long says what to do instead.
- A turn that fails gives its reason in plain words, once.
- A bot with no model of its own answers with the agent of your settings. Before, it took the last one used anywhere, so trying another model in a session, or writing to a bot set to one, changed what the next chat with it ran on.
- What a bot or a helper runs on no longer becomes what your next session starts with.
- `smithy stop` ends the daemon at once, also while it waits on a slow GitHub or Linear. Before, it could take 5 seconds and end with "background loops still running".
- Notifications reach Safari and iPhone. Apple refused every one, because of who smithy said it was.
- A browser notification no longer repeats what the open page just told you, and makes no second sound.
- Desktop app: links open in your browser. Before, a click on one did nothing.
- Desktop app: images can be dropped into a chat.
- Desktop app: with no smithy running on the computer, the first screen says so, looks again when you ask, and can connect to another computer. Before, it said "not a URL" and connecting never worked.
- Desktop app: choosing another server from the menu bar no longer closes the window when this computer has no daemon.
- Desktop app: cmd with +, - and 0 changes the size of the page, and the window buttons sit in line with the bar.
- Desktop app: a click on a notification opens what it was about.
- Images waiting to be sent, and in the chat, keep their own width, so several fit in a row on a phone.
- A file let go outside the message box no longer replaces the page, and a file that cannot be added says so.
- An image added before the chat began is kept with it. Before, it went when smithy stopped.
- A chat that starts with an image is titled with your words, not with the path of the file.
- In the welcome, the way of talking under the pointer keeps its background, so its words can be read over the painting.
- The app does less while bots work: faces and dots move together at 30 frames a second instead of at the rate of the screen, and only the fire or the light beside a chat goes at 60, while the bot works and the window has the focus, and a page you do not see stops asking for numbers.
- "Reduce motion" in Settings now stills everything, as the system's own setting does.
- On a phone the page no longer moves down when the row of bots appears.
- The Board says why a read failed.
- Asking in a chat for auto or manual mode says that it counts for every bot. A bot with a mode of its own says so, instead of answering that it changed.
- A task that only waits for another one is no longer shown in red as "blocked".
- A new automation starts in the project you are in. With no default project set, it was made without a folder and failed when it ran.
- Routines at the same hour no longer cover each other on the line of the day: they show as one, with how many.
- The Board said there was no project when there was one, and hid **Start** until you pointed at the task.
- When a page cannot be read, it says what, why, and lets you try again.
- A project's page lists the sessions that need you first.
- Removing the Composio key asks first.
- Session kit no longer says "not installed" of an agent that is ready.
- Empty pages say in plain words what will be there and how to start.
- After a restart, a question nobody waits for any more is closed and says why, so Decisions and Sessions agree on what needs you.
- A question that still works after a restart (merge this, use this model, turn on this routine, create this bot) leaves its session under **Needs you** until you answer.
- Storage, Channels, Devices, Servers and Doctor say what could not be read, why, and let you try again.
- On a phone: settings fields no longer zoom the page, small links are easier to tap, and a row does not stay lit after a tap.
- The tables of Usage and Stats scroll with the keyboard, and a screen reader hears which agent and model a new bot has.
- On a phone every button answers in 44px around it, a tap outside a menu only closes it, and nothing stays lit after you touch it.
- A menu near the bottom of the window opens upwards instead of ending out of sight.
- Notices show over an open window or a review, where they were hidden behind it, and a screen reader hears each one once.
- Search leaves you in the composer of the chat it opened, menus give the focus back to their button, and Tab past the end of a menu closes it.
- Selecting text in a window and letting go outside it no longer closes it.
- The full screen and windows no longer open with a ring on their close button, and the page behind the full screen takes no keys.
- With the page zoomed in, the bots go up beside the menus and leave room to read.
- Windows high contrast shows the edges of buttons, fields and switches, and what is chosen.
- Two faces no longer take each other's colours.
- On a phone the row of bots goes back to its start when you leave a bot, and stays where you scroll it.
- What one bot asks or answers another reads as it was written, without the words smithy adds for the agents.
- A long folder path no longer makes the Storage page scroll sideways on a phone.
- A permission, or anything else that takes only one of its options, no longer offers a field for your own words: the answer was refused. The same in the terminal.
- `mcp.tools.<name>` set to `false` also holds for agents that run on an API key.
- "Done" in Stats counted a pull request twice when it got ready and merged.
- Stats of one project showed none of the workers started in it.
- How long a task took, its title and its checks no longer go missing when it began before the period.
- On a phone the chart of workers started showed half of the time it said.
- A chat no longer posts Claude's internal result (JSON with tokens, costs and times) in place of its answer: recent Claude Code versions print its fields in another order, and smithy only knew the old one.
- The forge beside a chat burns low when nobody works, instead of going out, and throws more sparks the harder it burns.
- A question about merging a pull request closes when somebody merged or closed that pull request.
- The menu of the machine lists the projects your sessions ran in, not only the ones you added.
- Projects has a search again, and folders made for a while (temporary ones, worktrees) are rows under your projects.
- "Not yet" and "Hold" have a clock, not a cross or a list, and a question's icon comes from what it asks.
- Sessions showed the same count of changed lines for every session of a folder. The count now shows only when the folder belongs to one session.
- The time a session worked counted the hours between your messages.
- An agent that could not start showed the help of the command line as its reason.
- A question answered in a chat app showed a number and not the app.
- Doctor showed a failed check as plain information and could say that everything was in place. Failures come first again.
- Doctor says the state of smithy in words, offers to copy only real commands, and waits when another window already runs the checks.
- An agent's page shows the right share of its limit and names the limit. It showed 0% or 1%.
- Settings names every value in words instead of its internal name, and sounds are only in Notifications.
- Skills says what each of smithy's skills does in one plain line; opening it shows the text agents read.
- Apps says that a key does not work and where to get one.
- On a phone, bots keep two equal columns, a bot's page keeps its buttons by the title, and settings keep small controls on their line.
- The form of a bot shows the whole of what it does, and names the model it runs on.
- The limits of a subscription show their real percent. They always said 0% or 1%, and never warned.
- The Board shows the task lists of every project when none is chosen, and their cards can be moved.
- Stats shows the workers started in the last 24 hours again: the polls of the watcher had pushed them out, and the hours were wrong when the server is in another time zone.
- Stats counts what waits on you the way the inbox does, and each other number says what it counts.
- A session without a named agent counts for the agent that ran it, not for one called "default". An agent used through ACP is the same agent in Usage.
- The list to bring in a session leaves out the ones smithy started itself.
- A plan without a title is called by its first task.
- Two runs of the bench are named by what tells them apart, instead of First and Second.
- On a phone, a routine shows its whole name and when it runs next.
- Times of automations are in 24 hours, and say when they are in your time and not the schedule's.
- The speed of an answer counts only the time the model worked. In a conversation with Claude Code it fell with every message, down to 2 tokens a second, because Claude Code reports the time of the whole conversation.
- A bot that another bot makes shows in the bar at once. So does one that was edited, archived or brought back in another window.
- A side question no longer changes how full the context of its session looks.
- Settings are easier to find your way in: what most people change comes first, titles and help say what a choice does, and parts you do not use (Linear, the decision model, webhooks, remote access) wait as one line with Set up.
- Numbers show their unit and stay inside their limits, so + and - no longer end in an error.
- "Notify about" lists merged pull requests and failed checks. They were always sent, could not be turned off, and went silent when you removed any other alert.
- Test command is gone from the settings screens: it was saved where nothing reads it. Set it per repo with `smithy config set --repo stack.test`.
- In a narrow terminal, `/config` always shows the tab you are on.
- In light mode the arrow of the send button was white on grey while there was nothing to send.
- `smithy pr merge` in a bot's session is turned away to the tool `merge`, so a bot that must ask before it merges always asks. Everywhere else it merges as before.
- `smithy setup status` is short: what is installed, what is missing or not chosen yet, and the command that sets it. `--all` lists every setting.
- A warden worker started for a hard task runs on the strong model it was given. In the background it ran on the cheapest one with that role.
- `smithy agent --model` takes the model as `smithy route` and `smithy roster` print it. The agent used to get a name it does not know.
- "use-smithy setup" asks the two or three settings that have no default. It asked for every unset one, which had grown to more than fifty.
- In a bot's chat, the skills merge with the tool that checks and asks, and come back when the checks end, as the bot's own instructions say.
- In Codex, refine starts only when you ask for it.
- API backend: a reply cut off by the provider is reported as an error instead of passing as complete.
- API backend: errors from OpenAI and compatible services show the provider's message, and a prompt that is too long is compacted there too.
- API backend: an API key is never sent along when a provider redirects to another host.
- The first run is one continuous sequence. Choosing where smithy runs, its setup, the welcome and the home go from one to the next with the same background, and the window is no longer closed and built again in the middle.
- "Try again", "Connect to another computer" and "Update it for me" go on in the same page, and a setup that takes less than a second does not flicker.
- The steps of the welcome leave as the next ones come. Before, the page went empty between them.
- When the app opens, its bar stays in place. Before, it showed, went away and came back.
- With less motion the first screens change at once, with no empty moment.
- A permission question asked after smithy restarted could stay hidden, so the agent waited for an answer nobody was asked for. It shows and notifies now.
- Routines in places where the clock changes at midnight, such as Chile and Cuba, stopped for good on that day. They go on.
- A conversation shows what it is really doing: a message sent right after a stop no longer leaves it as "stopped" while it works, a message sent while it asks you something keeps the question open, and one that waits for a free slot keeps saying so.
- Compacting a conversation that waits for a free slot no longer leaves both waiting for ever, and compacting a stopped one keeps its effort and fallback models.
- After a lost connection the web app no longer opens two connections, shows half a history as complete, or keeps background jobs of a smithy that has ended.
- A reminder you cancel at the last moment is not acted on, and a worker's question is not lost when smithy stops at that moment.
- A schedule that watches GitHub or files starts from what is there when you turn it on again, instead of running for everything that happened while it was off.
- A side question whose answer was lost says so instead of thinking for ever.
- A key that an agent writes is masked also when it comes in two pieces.
- Text fields no longer get a thick orange border when you write in them, and the keyboard focus on buttons is quieter.
- Menus have one border all around, their lines go from edge to edge, and the choice of agent has room around it.
- Nothing shows a scroll bar. A list that goes on fades at that end.
- The model button says the name of the model, not its id.
- The speed under an answer counts the time the model writes, not the time its tools take. While an answer comes it is an estimate, with a ~.
- An open artifact fills the window and is the only thing that scrolls. The page scrolled too, and took its title and buttons out of view.
- A bot that comes with smithy offers to be reset, as it never goes.
- On a tablet and in a narrow window the dots behind the home no longer run through its words.
- On a phone each page of Settings says what it is about under its name, before the search, and the small crosses that take a notification off are easier to hit.
- On a phone no half line of text shows under the button of the welcome.
- `smithy uninstall` left the background service behind, which tried to start a smithy that was gone.
- A startup file that smithy created only for its PATH line is removed with the line.
- Updating from v0.32.0 or older with the daemon as a service (on Linux, any daemon) starts the new version. It said it had restarted, and the old one went on; after the next login it could fail to start at all.
- A service set up from Homebrew comes back after `brew upgrade`, the next time you open `smithy` or the desktop app.
- A page left open while smithy is updated loads again by itself when you use it. It went blank.
- Agents that talk straight to a provider's API start on a Mac when smithy runs from the command on your PATH. They said "smithy-ai not found".
- The usage page says what it counts: "41 messages in 7 days".
- The docs match the code on alert kinds, the status trigger and upgrades from 0.31, and the release checks fail when the Docker image would install an older version.
- Text or images you had not sent could follow you to another session.
- The chat no longer lets go of its end when a question opens under it.
- `/bots`, `/tend`, `/links` and the commands that open a part of Settings go to the right place.
- A command that ends at once, or that you stopped, no longer shows a notice.
- A session that ended while the page was open now shows "Not signed in" and what to do, instead of a page that never connects.
- The desktop app's page goes from 70% to 200% with the keyboard or the wheel, where it went from 20% to 1000%, and the size you leave stays.
- What moves behind a page fills it after its size changes. Zoomed out, it kept to a corner.
- The first screen has no dark box behind its words, and its second button takes the colour of the forge.
- What you can do with an answer has no box of its own behind it.
- When every agent of a bot or a session has reached its limit, the chat says which one and what to do, and not "every entry failed".

### Details

- TK-240. `ContainerHandler` (`SMITHY_DAEMON_LISTEN_ALL=1`) answers 403 on every route, `/v1/hello` and the web app included, unless the Host is loopback and the peer is loopback, the container's default gateway (`/proc/net/route`: how Docker shows the host's own `127.0.0.1`) or in `daemon.trusted_proxies`. A LAN peer with a forged `Host: localhost` was served before.
- `http://127.0.0.1:7477` on the Docker host works as before. What stops: `/v1/hello` from another machine or container, and a proxy in another container that is not in `daemon.trusted_proxies`. A non-loopback Host got 401 and now gets 403.
- Where Docker runs in a VM or rootless, every peer shows as the gateway and only the Host is checked, so the port still belongs on `127.0.0.1`.
- No TLS in the daemon: `smithy remote on --tailnet`, SSH and a TLS proxy already cover other machines, and a self-signed certificate would need pinning in every client.
- TK-246. No model: a rule counts only when every word of it is known to its matcher and its command, path or dependency list exists in the repo; conditions, exceptions and negations are listed as not checkable. Rule text never reaches the workflow or hook, only commands rebuilt from checked words.
- The PR's commit is made with a private index, so the checkout, index and git config are untouched; a failed push removes the new branch. An existing workflow, hook or hook manager stops it.
- An agent's shell, or one the daemon started, can list and preview but not approve, with or without `--yes`.
- `gitx.OpenPR` and `gitx.Subject` are split out of `smithy pr create` and `smithy commit`.
- TK-247. Nothing reads `models.<harness>.<tier>`, `roles.cheap`, `roles.strong` or `roles.decisions` any more, and the commands and names that used them are gone: `smithy config model`, `smithy config set-model` and `smithy agent --role cheap|strong|decisions` (use `smithy roster`, and `--role build` or `--role decide` with `--model <tier>`). `roles.main` and `roles.btw` work as before.
- If you skip 0.32, nothing breaks and no model is guessed from the old settings. smithy says there is no roster: `smithy route` prints `-`, `smithy agent --role <role>` stops, and a run with only a tier, or `smithy consult`, uses the CLI's default model and says so on stderr. That default can be a costly model, so set a roster. `smithy doctor` and Settings → Models say it too.
- The old keys stay in `config.json` unread; `smithy config unset models` removes them.
- Command output digests run on the roster's cheap model of the session's harness (they read `models.<harness>.cheap`).
- `auto.statuses` (TK-292): the OR lives in `auto.Settings.Qualified`; `auto.Issue` carries `Status`
  (the source's own name) and `Watch` (outside the source's filters, returned only so its status is
  seen), so another source joins the rule by filling them. The Linear filter is an `or` of
  `linear.states` and the names (any case); with the setting on, polls after the first read issues in
  any state. GitHub keeps the label.
- Approved again: `~/.smithy/auto/state.json` gains `left`, `pending` and a launch's `ended` (older
  files load). An issue is queued again only after a poll or smithy's own report saw it outside
  `auto.statuses`, and never while queued or running; it gets its stronger retry back.
- `smithy auto report` picks a Linear started or completed state outside `auto.statuses` when the team
  has one, so work that starts always takes the card out of the approving status.
- The board keeps the Linear status of a synced task (two columns, `linear_status` and `linear_left`)
  and puts a finished one back to `todo` when its issue is approved again; `intake` still holds it.
- Existing `connect.<app>.*` and `notify.telegram.chat` settings work as before, and open threads and pending decisions carry over (TK-293, ADR 0026).
- `connect.json` keys its state by channel, with one connection per bot token; `GET /v1/connect/channels` lists the channels and `POST /v1/connect/test` takes an optional `channel`.
- `connect.channels` and every `connect.telegram|slack|discord.*` key are read from your user settings only: a repo's `.smithy/config.json` can no longer set them.
- A channel's prompt is added to the system prompt of its sessions and changes no permission.
- Issues a bot makes carry the `intake` label, which `smithy auto` now honours in every source, also with `auto.mode all`. Moving one to an `auto.statuses` status or adding the `auto.label` label approves it; until now a synced board task also needed the label removed (TK-294, ADR 0026).
- They land in Triage, else in the first backlog status, and never in a status that starts a build or a spec. With several teams in `linear.team` the first is used, read as in the channel's project.
- New kinds `spec_written` and `spec_failed` in `notify.kinds`, on by default; a list you set yourself needs them added. The spec step wins over the `auto` label (TK-295).
- The spec is one marked section below the original description, which stays byte for byte; moving the issue back rewrites only that section. Text and status change in one update, on the issue read again right before it (TK-295).
- A status in the spec step never starts a build, also with `auto.mode all` or the `auto` label; an overlap with `auto.statuses` is refused when it is set and when auto mode loads.
- Spec runs are read-only, count toward `auto.max_per_day` and `auto.max_cost_per_day`, respect pause and hours, and resume after a crash without writing twice.
- With the spec step on, an issue approved again while it waits in the queue is built with its new text.
- `smithy doctor` checks the new status names against the Linear teams.
- TK-296. `deploy/docker/compose.yaml`: volumes for `~/.smithy`, `~/.claude`, `~/.codex`, `~/.config/gh` and `/work`, no published port, a health check on `/v1/hello`, secrets from an ignored `.env` (`.env.example` names them).
- `deploy/docker/entrypoint.sh` runs `smithy skills install` before `smithy daemon`, once per container (a stamp outside the volumes, so a new release refreshes the skills), then execs the command: signals and exit codes are the daemon's. A failed install only warns. Offline tests in `tests/docker/run.sh`.
- Image: git uses gh's credential helper for github.com; `CLAUDE_CONFIG_DIR` keeps `.claude.json` in the `~/.claude` volume; `procps` lets smithy tell a reused pid from a live process.
- `SMITHY_SOURCE` picks the Dockerfile's last stage: `release` (default; install.sh with its checksum and attestation checks) or `checkout`, which runs `tools/scripts/release-build.sh` on the build context. BuildKit builds only the stages it needs.
- `tests/docker/e2e.sh` (by hand; needs Docker) runs the real image against `apps/cli/internal/x/testkit/fakes`: Discord, Linear and GitHub under their own host names, with a test CA, on a network with no way out. The product has no test hook.
- `smithy agent` prints its CLI's errors on stdout, which spec runs left out of their message.
- `auto.Outcomes` matched a launch (`auto-<date>-1`, `01`) with its card's name only when they were equal; `smithy batch init` names the card `<repo>-auto-<date>-1`, `auto-<date>-1-01`.
- With several bots in one channel, a thread stays with the bot that opened it, and `#smithy`, `smithy:` or untagged messages go to the first channel in the list that takes them ([docs](docs/settings.md#several-bots), ADR 0026).
- `POST|DELETE /v1/connect/channels` and `PUT|DELETE /v1/connect/bots/{app}/{bot}` take only the daemon's own token, answer 409 to a change made on an old list, and never return a bot token.
- Channels from older settings (`notify.telegram.chat`, `connect.<app>.*`) stay as they are until you edit, move or remove them.
- Escape in a question over Settings closes the question instead of leaving Settings.
- A page runs in a sandbox with an origin of its own: it cannot read the token, call the daemon or fetch other sites (ADR 0028). Kept in `~/.smithy/artifacts`, at most 500 files and 50 MB each (TK-308).
- `ledger init` offers one line for a new AGENTS.md: a document is not a veto when a cheap trial can settle a doubt. In a blind test of five past decisions it corrected one, 0 of 3 runs to 3 of 3; the other lines tried did not help and are left out (TK-309).
- The web app, paired devices, saved servers and `POST /v1/decisions` can now only deny a `secret:` decision (approve answers 403). Before, anything that held the daemon's token could approve, agents included ([docs](docs/autonomous.md#calls-with-a-stored-key)).
- `smithy proxy approve|deny` and the TUI refuse to approve inside any agent's shell or one the daemon started, not only under `--profile auto`.
- `events.AnswerSecret` is the one writer of answers, under a lock across processes; `secret_ask` events gain `from`, `until` and `session`, and decisions gain `until` (TK-39).
- `bypass` covers chats, unattended runs, agents over ACP and `api:` agents. Read-only runs, `auto.sandbox native` and the dangerous-command guard work as before. The setting is read from the user settings only, never from a repo. `SMITHY_AGENT_PERMISSIONS` changes its default.
- In a container an agent can then use every login it finds: docs/docker.md says which narrow keys to give it.
- The tool `sessions` lists and reads the other conversations, and `send` takes any of them or the name of a bot. A session writes at most 10 messages an hour to one that is not its family.
- A message from another session gives no rights: a bot asks before it merges for one, and a coding session does not merge for a bot.
- Agents that run on an API key can talk to other sessions too.
- `smithy mcp --apps` gives a session `apps_search` and `apps_run`. The daemon holds the key, checks each call and talks to Composio, so no agent sees the key (ADR 0027, [docs](docs/apps.md#apps)). Nobody may use an app by default; the choices are in `~/.smithy/apps.json`.
- A personal key goes to Composio's MCP server and not to its REST API. The daemon calls it; agents still get `apps_search` and `apps_run` and nothing of the server's own instructions, remote shell or workbench (ADR 0027).
- With a personal key every action asks unless you said "always allow" (`always` in `~/.smithy/apps.json`), and none runs without your own connected account, so Composio's paid ones are not used.
- MCP tool `wake` (`set`, `cancel`, `list`), action `ask` of the tool `bot`, and `event` and `label` in the tool `routine`. New schedule event `pr_opened`.
- Limits: a wake is 15 minutes to 60 days away, five at a time, and six in a row without a person; a question goes through three bots, each side writes five messages at most, and a conversation asks eight an hour.
- `DELETE /v1/sessions/{id}/wakes/{wake}` cancels one.
- New MCP tool `merge` for chat sessions; `mcp.tools.merge false` turns it off. `gh pr merge` in those sessions points to it.
- A pull request that got new commits after you were asked is not merged.
- A project without checks can be merged, and smithy says that it had none.
- `PUT /v1/bots/{name}` takes `channel`, or `new_channel` with `app`, for a new bot. The answer says in `said` what came of it.
- MCP tool `bot` (`list`, `propose`) in the session of a chat thread, over `POST /v1/bus/bot`. The proposal is kept in the question (`makes`), so it outlives a daemon restart. A routine's session cannot propose until a person writes in it.
- Permissions for a new channel: Discord Manage Channels, Slack bot scope `channels:manage`, Telegram Manage Topics ([docs](docs/settings.md#bots)).
- A Telegram topic is `"channel": "<group>/<topic>"` in `connect.channels`. All of it is one conversation, since topics have no threads.
- `POST /v1/sessions` takes `bot`, the name of a bot, instead of an agent and a model.
- Removed: `idea:` in the main Telegram chat, with its plan and its yes or no, and `POST /v1/chat/intake`. Write to a bot in a chat channel instead.
- `smithy auto report` takes a new state, `ready`; `completed --pr` from an agent counts as `ready`, and the loop reports the merge.
- A bot in auto mode whose GitHub token may not read the checks of a pull request asks before it merges. GitHub answers "no checks" to such a token. Give it read access to Actions and Commit statuses.
- A schedule has a time zone, `tz`. A routine is turned off after three failed runs in a row and runs at most every 15 minutes.
- `auto.merge` takes a third value, `main`. In batches it is `auto`: their pull requests to the default branch stay yours.
- Two bots can write to each other 12 times until you or a routine write again; it was 5 in all.
- A bot that another one asked merges by itself only when every bot in the line is in auto mode. A session that a bot started never does: it sends the pull request to that bot.
- The file of a bot you delete is kept in `~/.smithy/bots/archived/`.
- Reactions need the permission Add Reactions in Discord (new in the invite link) and the scope `reactions:write` in Slack. Without them everything else works, and the daemon log says so once.
- `config.set` stores a number of 2^53 or more as text, since JSON numbers are read as float64. An id saved before this must be set again.
- `docs/settings.md` gave `fix` as the default of `tend.daemon`; it is `off`.
- `smithy agent --resume <session>` continues a session of the harness, and a run with `--log <file>` leaves its id in `<file>.session`. Exit code 76 means the session could not be continued and nothing ran. Works with Claude Code, OpenCode, Codex and agents over ACP that offer `session/resume` or `session/load`; the others still get the conversation in the prompt.
- A chat with no agent chosen (`session.agent` unset) continues too: smithy now names the installed CLI it runs, so it also shows that agent's tool calls and usage.
- A new harness session starts when the old one is gone, when the agent, model, folder or instructions change, and after a compaction.
- The cost of a turn in a continued session is the turn's own, not the session's total.
- Go: bubbletea 2.4.1, x/ansi 0.12.2, tailscale.com 1.106.8, x/crypto 0.62.0 and the indirect modules. Held: wazero 1.11.0 (qjs 0.0.6 does not run on 1.12), `gvisor.dev/gvisor` (the commit tailscale.com requires), `gaissmai/bart` 0.30.0 (0.31 is a breaking release tailscale.com is not written for) and `modernc.org/libc` 1.83.2 (sqlite wants the version it pins).
- Web and desktop: virtual-core 3.22.2, TypeScript 7.1.2, Vite 8.4.5, Playwright 1.66.1, Tauri 2.13.1, tokio 1.55.0, window-vibrancy 0.9.0, and both lock files.
- Tools: cloudflared 2026.12.2; the Docker image uses Node 26 LTS on Debian 13; CI runs Node 26, golangci-lint 2.16.0, bun 1.5.0 and tidy 2.2.3. The demo workflow keeps vhs 0.9.0.
- Dependabot watches `apps/web` and `apps/desktop` for npm updates; it pointed at a folder that no longer exists.
- Each platform archive and the desktop app hold `smithy-skills.tar.gz`; `smithy setup machine` and `install.sh` keep it beside the binary. `smithy skills install` downloads only when that file is missing or broken. The separate release asset stays for older versions.
- `smithy setup machine --replace-newer` replaces a newer smithy, and changes nothing when a newer one changed the database or the format of the saved keys. `--check` has `reads`, which says that beforehand.
- The Go tests no longer leave `smithy-test-home-*` and `daemon-smithy-ai-*` folders in the temp dir.
- The page hands the graphics card 0.8 MB for each new image instead of 21 (at 1440 by 900 on a Retina screen), 2.4 instead of 59 at 2560 by 1440. The next two images are made ahead, while nothing changes.
- On Windows the images look as they do on the Mac: a little brighter than before.
- A coding session burns as a forge: soft waves of heat over the coals and sparks at each step, not a realistic fire.
- The switch of the background, in the corner of the home, hides after a moment and comes back when you point at the corner.
- Before it deletes your bots, chats and keys, smithy shows the word to type apart from the sentence, in the app and in the terminal. It is `remove` in both; the terminal still takes `purge`.
- GitHub gives fine-grained tokens no permission for check runs. When it refuses them, `smithy verify`, `wait`, `pr-state`, `pr merge`, the pull request viewer and the bots' `merge` read the workflow runs and jobs and the commit statuses of the head commit, set against GitHub's own sum of all checks (`statusCheckRollup.state`, else `mergeable_state`). Anything that cannot be read, is on more than one page or still runs is never green. `pr-state` says what is missing in `why`; `verify` and `wait` on stderr. `pr merge` does not merge then: look at the pull request on GitHub and merge it there.
- A check result that smithy does not know counts as unfinished, not as nothing.
- The workflow trigger "a pull request went red" still needs a token that may read check runs, or the login of `gh`.
- The dots change each time the home opens until you pick one. An image you had chosen stays, and so does the background you had turned off.
- With reduced motion the drawings stand still, and they change only when you open the home.
- `ui.home_art` keeps its values; how often the images change is kept on each device.
- `install.sh` checks releases up to v0.32.0 against the attestations GitHub keeps under `Zovaris`, and later ones against `sthbryan/smithy`.
- `smithy` looks for the daemon it started every 10 ms, not every 100 ms.
- `smithy setup machine --check <smithy>` compares another smithy command with this one, in one line of JSON; the app asks it before it runs `daemon --bg`.
- `cli/` in the app's resources holds the release's `smithy`, `smithy-md`, `smithy-ai` and `rg`. `apps.yml` takes the archive of the same tag, checks its checksum and attestation, and runs the smithy inside every installer before they are published. `node scripts/cli.mjs local` does it from a checkout.
- The app runs `smithy setup machine --json` from there. `client.local_daemon` is no longer read: the choice is `local` in the app's `servers.json`.
- The macOS disk image grows from 4.7 MB to 33 MB. ADR 0024 has the amendment.
- `install.sh` downloads with curl only. The checksum is always required; the build attestation is checked when `gh` is installed, recent and has a stored sign-in, and then a missing, wrong or unanswered one refuses. `SMITHY_ALLOW_UNATTESTED` is accepted and ignored.
- `smithy setup machine --json` prints one line, `{"ok":true,"version","bin","path","skills","daemon","brew","warnings"}` or `{"ok":false,"error","busy"}`. It never replaces a newer version, and restarts a daemon with working sessions only with `--force`.
- A service now records the command on PATH, not the version folder; an update rewrites that one path in an installed service. A daemon started outside a shell (no `SHLVL`) reads PATH from the login shell.
- `POST /v1/update` answers 409 with the reason when `smithy update` ends at once.
- `deploy/docker` builds a release without a GitHub token too, on the checksum alone.
- New setting `bots.main` (your own settings only) and new key `like` in a bot's file. `GET /v1/bots` has `main` and `starts`, and is empty on a new install until its first bot is made; `welcome_steps` has `bot`.
- `GET /v1/setup` lists `ways` or `needs` for an agent that is missing, and `POST /v1/setup/agents/install` takes `with`. The catalog has `Mise`, `Brew` and `Builds`.
- `GET /v1/setup` has `welcome_steps` and `container`; `GET /v1/agents/{id}/login` says if a CLI is signed in, and `POST /v1/setup/agents/login` (daemon token only) runs the sign-in of a CLI that needs no terminal. The catalog has `SignedIn`, `Browser` and `Windows` for it.
- `POST /v1/projects` takes `{"in","new"}` to make a folder and add it, and its answer has `added`; `GET /v1/fs` has `wide`.
- Agent installs run with `pipefail` and no controlling terminal. A new install opens on the welcome and not on Settings.
- The terminal's welcome no longer walks the model, API keys and notifications: `/model`, `/keys` and `/config` have them.
- TUI: the chat's text areas live behind a pointer (`boxed`), so the chat model Bubble Tea copies at each message is under 5 KB, not 42 KB: 6 MB less code and `BenchmarkChatFrame1k` 437 to 241 µs, `BenchmarkChatFrame10k` 671 to 475. `TestChatViewStaysSmall` keeps it so; recorded frames (`testdata/inputs.golden`) prove the screens did not change.
- Web assets are embedded as `.br` and `.gz` only; a client that takes neither gets the `.gz` unpacked. `index.html` and `sw.js` keep their originals.
- Package-level regexps compile on first use (`x/lazyre`): a start allocates 1 MB, not 4.5, and runs no garbage collection. `TestStartupAllocatesLittle` guards it.
- The repo's settings are found with one git call, not three, and with none outside a checkout. `GET /v1/setup` asks git once, not once per skill (45 to 6 ms).
- Web: the tabs beside a chat count the steps instead of building the timeline at each streamed word (its cost was the square of the steps). In a chat of 1500 turns with the CPU slowed 4 times, 600 streamed parts take 0.4 to 0.7 s of script, from 6.6, with at most 2 long tasks, from 60.
- The web's first load has one budget for both builds, 24 KB gzip (it was 36 and 40; ADR 0010).
- The page that lists the agents no longer waits for npm and pnpm to answer, which could take seconds on a slow computer.
- New setting `auto.model` (`<agent>:<model>[#low|#medium]`, your user settings only): the model of every worker auto mode launches. It wins over the roster, the `model:` labels and `auto.retry_stronger`.
- `batch.json` items show the choice as `pick`; `smithy agent` applies it and `smithy brief --subagent` refuses such an item.
- The MCP tool `model` exists only in the session of a chat thread. Workers, child sessions and nested agents do not get it, and a model named in an issue or a task file never counts.
- The sidebar is gone. Code sessions are one click away in the bar, or pinned at the left with ⌥[ or Alt+[.
- The first load of the web app is about half of what it was.
- `POST /v1/memory/{id}/restore` and `/unreject` undo a forget and a reject.
- `GET /v1/agents/{id}/version` is what an agent CLI answers to `--version`; the Agents page shows it.
- Two packages fewer: the web app no longer uses `@zovaris/sephiro` or `@winkfold/avatars`.
- A new event, `session_tool_start`, goes out when a call starts. Clients that do not know it ignore it, and a replay has only the starts without an end. OpenCode and agents over ACP report a call only when it ends.
- The web app asks the live channel for the short form of its history (`compact`): the parts of a streamed answer joined, and what a later event replaces left out. A long one no longer drops the connection.
- Answers and live messages over 1 KB are compressed for a client on another machine; on the same machine nothing changes.
- The daemon starts faster on a large store and holds about half the memory after pages load it.
- The web app's offline copy drops the files of an old version.
- `DELETE /v1/workflows/<name>`: 400 when a schedule runs it, 409 while it runs.
- `#/automations?bot=<name>` opens the form for a bot. A name is turned into small letters, numbers and hyphens as you type.
- The project switch reads the same in Decisions, Automations, Stats and Usage.
- As the daemon starts it answers open `perm:` and `workflow:` questions, and the `ask:` ones of a session whose turn was cut, with "closed: smithy restarted, so nobody waits for this answer", by `smithy`. Before, a `perm:` question without a "deny" option stayed open, also when its wait ran out.
- `Select` says its value with its name, an off switch and an empty box have an edge with enough contrast, and fields are 16px on a phone so it does not zoom in.
- Android shortens the page when its keyboard opens (`interactive-widget`), and the search ends above it.
- Settings `you.*` and `people`, in your own settings file only: a repo cannot set them, and `config_get`, read-only devices and the logs do not show them. `smithy config unset you` deletes yours.
- It goes in front of a message, not in the system prompt, and only when it is new, changed or 40 messages old, so prompt caching keeps working. Code sessions get it; children, workers and workflows do not.
- The new tool `person` saves only what the person wrote in that same message. A bot asks for a name one time at most.
- `#/components` shows every piece of the web's kit in its states, in light and dark, made from the kit itself.
- `kit.skills_off` holds the names. Claude Code takes them as `skillOverrides`, Codex in its private config and OpenCode in its permissions; a skill that only other agents load shows no switch. API: `GET /v1/skills`, `GET` and `PUT /v1/skills/{name}`.
- `GET /v1/tools` counts the tool calls already in the event log. Codex and ACP sessions write none, and the page says so.
- `GET /v1/stats?period=24h|7d|30d` (24h by default, 400 for another) and `?tz=<zone>` there, on `/v1/usage` and on `/v1/usage/life`; without a zone, or with one it does not know, days are the daemon's. 7 and 30 days are local days, today included, as Usage counts them. The report adds `period`, `from`, `note`, `launched` (slots of 15 minutes, 2 or 8 hours) and `sessions` (started, cost and tokens in the period, from the usage events). Each count is compared with the same stretch one period earlier, only when the record holds it.
- The daily cap and the spend against it stay on the daemon's own day.
- Stats read at most 60,000 events of the last 60 days; `stats.Snapshot.History` is gone, `Events` holds them all.
- `api.PlanInfo` adds `why`, `session` and `project`. `smithy task-dir` writes the daemon session it runs in to `.session` in a plan folder under `~/.smithy/plans`; the first one stays.
- Install commands, update checks, the desktop updater and the docs point to `sthbryan/smithy`; the Go module path stays `github.com/Zovaris/smithy`.
- `GET /v1/sessions` takes `background=1` for only the background runs, or `background=0` to leave them out.
- Settings > Session kit chooses the skills smithy hands to every agent (`kit.skills`); the Skills page turns a skill off (`kit.skills_off`). Each setting has one switch.
- `tend.offered` is no longer shown in the web settings.
- In Channels, the alerts of Telegram, Slack and Discord stay folded until one is set.
- `GET /v1/usage` has `hours` (cost of each hour of the server's day, by agent), and each list of `GET /v1/tasks` its `project`. Neither changes what is stored.
- `PUT /v1/tasks/status` takes a task file of a known git project too, with the same path checks. A folder counts as known once a session ran in it.
- The Activity view keeps the last 50 polls, 500 other events and every launch, with ISO times.
- Smithy knows its own agent sessions by the `.session` file next to the log of each run, and compactions by their folder. A session whose files were deleted shows again.
- The title is one call with no tools, in an empty folder. Its cost counts for the session. When the agent cannot answer it, the title is the start of the message, as before.
- `smithy config set stack.*` without `--repo` is refused and says why. The default of `notify.kinds` now also names `pr_merged` and `ci_red`, which the daemon already sent. `usage.interval` and `usage.timeout` are checked as numbers.
- `GET /v1/settings` rows carry `min`, `max` and `zero`. The `Servers` group is gone: `kit.mcp` is under Agent, and there are two new groups, Safety and Access. Old links to Settings pages still work.
- The three "alerts" boxes for Telegram, Slack and Discord show only to who has something set in them; Channels does the same and more.
- The choice of home is kept on each device.
- When the daemon can't be reached from one of its sessions, `smithy pr merge` stops there and says why: it can't tell whether the session is a bot's.
- Skills audited against v0.33 (every command, flag, setting and file they name, by script): the queue of spawned agents is `roster.limits.max_running`, `smithy help --all` lists every command, Cursor's CLI is `cursor-agent`, facts about you go to smithy's memory, keys only through `smithy auth set`, and `agent.permissions bypass` turns the unattended allow-list off.
- Milestone review topics no longer assume smithy's own repo. The harness table keeps only what differs between harnesses.
- `smithy help auto` names the state `ready`, and `smithy help mcp` the tools of a bot's session.
- `smithy-ai` calls OpenAI (Responses), OpenAI-compatible endpoints (Chat Completions) and Gemini with its own HTTP clients; `openai-go` and `genai` are gone, `anthropic-sdk-go` stays (ADR 0012). darwin/arm64: 38.5 → 11.8 MB, 9.6 → 4.0 MB compressed, start 7.9 → 4.7 ms.
- Requests and results are held to recordings of the SDKs (`aihost/testdata/golden`); `golden_test.go` lists every deliberate difference.
- The helper's User-Agent is `smithy-ai`, without the SDKs' telemetry headers.
- A tool whose schema is a JSON `null` no longer crashes the helper.
- The app now writes its name Smithy; the command stays `smithy`.
- `ui.sounds`, `ui.sounds_needs`, `ui.sounds_done`, `ui.sounds_failed`, `ui.sounds_bot` and `ui.sounds_volume`. The sounds are made in the browser, so there are no audio files.
- Found with random sequences of actions checked against a model. `sessions_model_test.go` keeps one for the daemon's sessions, in virtual time and repeatable by seed, with each finding as a short case.
- smelt's property agent says how to test code that keeps state over time.
- Claude Code runs with `--include-partial-messages`. Codex and OpenCode give their text by whole parts, so theirs still comes a part at a time.
- `GET /v1/uninstall` is the plan `smithy uninstall` prints, and `POST /v1/uninstall` runs it in a process of its own that outlives the daemon. Both are for this computer's own token only, and refuse in a container.
- What that process could not remove is in a `smithy-uninstall-*.log` in the temporary folder; it deletes the file when all went well.
- With a HOME that is not the account's, only what is inside that HOME goes. In tests, removing anything outside the temporary folder panics.
- `uninstall.sh` hands over to the installed `smithy` when it knows all this.
- After `smithy update` from v0.32.0, run `smithy` once: that brings the new daemon in. Sessions at work stop when it restarts, so it asks first.
- v0.32.0 does not open the database of this version. To be able to go back, stop smithy and copy `~/.smithy/smithy.db` before you update.
- `install.sh`: the `smithy` in the folder of the version it replaces (v0.28 to v0.32.0) becomes a link to the new one, since the updater of those versions starts the daemon from there.
- The daemon answers a request for a script of another build with one that reloads the page, at most once every 10 seconds.
- Escape leaves a question for later, also one with several steps. A question cannot be answered with an image: it goes as a message.
- The token moves from `sessionStorage` to `localStorage` once the daemon has taken it; a refused one is forgotten. A link with a bad token no longer costs the browser its good one. Not a cookie: cookies ignore ports, so every program on 127.0.0.1 would get it (ADR 0022, amended). The daemon did not change.

## v0.32.0 — 2026-12-13

### Highlights

- A missing agent CLI gets an Install button in the web and the TUI: it runs that CLI's install
  command after you confirm it, instead of only copying the command.
- The smithy mark is now the smithy-web mark: an anvil with a diamond on top, in one orange colour.
  It replaces the steel anvil in the app, the favicon, and the desktop app and tray icons.
- See which commits are signed: `smithy commit signatures [<range>]` lists each commit as signed,
  unsigned, bad or unknown with a summary line; `--require` exits 1 unless every one is validly
  signed, so it can gate a script. `/commits` in the TUI and the web marks signed (✓), bad (✗)
  and uncheckable (?) commits.
- Opt-in check on pull: `git.verify_signatures` (`off`, `warn`, `require`; default `off`). When
  `smithy cleanup` fast-forwards the local base branch to origin, `warn` names the new commits that
  are not validly signed, and `require` names them and leaves the branch where it was.
- Auto-compaction threshold is now a choice of 50, 60, 70, 80 or 90% of the context window
  (`session.auto_compact_percent`, a selector in the TUI and web settings; default 90%). Other
  values are refused with an error.
- With auto-compaction off, a fixed safety net still compacts at 95% of the window, so a turn never
  runs into the model's hard limit.
- The Docker image's published port reaches the daemon: `docker run -p 127.0.0.1:7477:7477` (the
  README's command) works. Outside the image nothing changes; the daemon still listens on loopback only.
- Context limit: cap the context window for all models (`context.limit`), per provider
  (`context.limit_providers`) or per model (`context.limit_models`); the narrowest one set wins.
  The web settings pick it from steps of 100k, the model default or a custom value.
- Smithy starts on a machine with no agent CLI installed. Before, the daemon exited at once and
  bare `smithy` said only that it "exited before it listened".
- A conversation nobody wrote in for 30 minutes is compacted on its own, as `/compact` would;
  `session.idle_compact` sets the wait (`15m`, `40`) or turns it `off`.
- One install: `install.sh` installs the full CLI with its skills. The server, client and both roles
  are gone, so a fresh install chats without a saved server.
- Faster to open long chats, a smaller binary and a quicker `smithy doctor`.
- Smaller and faster start: `smithy` no longer carries the model SDKs; they run in a helper, `smithy-ai`, that starts only for a model call (the binary goes from 69 MB to 40 MB, `--version` from 8.3 to 6.1 ms).
- The web app, the desktop app and the TUI now run exactly the same smithy version as the daemon
  they talk to. On a mismatch they stop with "This app is vX, the daemon is vY. Update to
  continue." and one button that updates the side that is behind.
- Breaking, old paths removed: the live socket no longer accepts `?token=` (old clients get 401;
  update them); `daemon.idle_exit` and `--idle-exit` are gone and an old `daemon.idle_exit` in
  your config is now ignored without a warning (use `daemon.mode` and `daemon.linger`); a stale
  `auto.sandbox container` setting is refused (set it to `off` or `native`). A daemon older than
  v0.32 has no update button, so update it once with `smithy update`.

### New

- `SMITHY_DAEMON_LISTEN_ALL=1` makes the daemon listen on every interface (port `daemon.port`). It
  refuses to start without the daemon token. Every `/v1` route but `GET /v1/hello` needs the daemon
  token with a loopback Host; pairing, webhooks and paired devices are not served on that listener.

### Fixed

- `install.sh` on Windows without `unzip` unpacks with Windows' own `tar.exe`; Git Bash's GNU tar read the `C:` path as a remote host and failed.
- The container listener (`SMITHY_DAEMON_LISTEN_ALL=1`) now refuses `POST /v1/update`, even with the daemon token. Update the daemon from the host.
- `smithy uninstall` stops the daemon only when the recorded pid is still the smithy daemon; a pid reused by another program is left alone and the output says so.

### Details

- A long streaming session re-renders only the item that changed: each finished answer in view keeps its Markdown, footer and image refs instead of rebuilding them on every streamed token (`TurnRow` in `features/chat/conversation.tsx`, memoised on its item).
- The answer footer's time formatter is built once instead of on every render (`lib/turnmeta.ts`).
- A long streamed reply parses and renders only its open block on each token: finished blocks are kept as they were (`advance` and `Md` in `components/md.tsx`), so the per-token cost no longer grows with the reply.
- The daemon runs only the catalog's install command for a named agent, never text from the
  request. Entries that only name a page (dsh) have no Install button; Copy stays.
- `POST /v1/setup/agents/install` runs the command with a 10-minute limit, one install at a time,
  and reports whether the daemon's PATH now finds the CLI.
- In the TUI, picking a missing agent shows its command; picking it again installs it.
- The desktop icon keeps its dark rounded badge, the web icons keep their full dark square, and the
  tray icon stays a black template.
- Installed web apps pick up the new icons after a reload: the offline shell cache moved to v8.
- Signature states come from git's own check (`%G?`), so they follow your `gpg.format`,
  `gpg.ssh.allowedSignersFile` and keyring. A good signature from an untrusted key counts as signed;
  expired, revoked and uncheckable signatures are unknown.
- Smithy installs no git hooks for this.
- The window is the model's, or the context limit (`context.limit`) when one caps it. A context
  limit no longer turns auto-compaction on by itself; the 95% safety net covers it.
- CLI sessions, API sessions and the `smithy agent` API helper all follow the same rule (the
  percent when auto-compaction is on, 95% when off); API runs used a fixed 80% of the cap before.
- TK-227. `ListenAll` (auth.go) binds `0.0.0.0` and refuses an empty token; `ContainerHandler`
  (server.go) gates `/v1` on `Authorize`. The Started hook (main.go) serves it in place of the
  loopback TCP server and reports `daemon.json`'s address as `127.0.0.1:<port>` so local clients keep
  working. The Unix socket is unchanged.
- The image sets the opt-in (`deploy/docker/Dockerfile`) and exposes 7477. It holds no token; the
  daemon creates `daemon.token` in the volume on first start, as before.
- The cap sets the window shown as context usage (`/context` names the level that set it), the
  auto-compaction threshold, the earlier conversation a CLI turn carries, and when API sessions
  compact their own messages. A cap above a model's window changes nothing.
- codex receives it as `-c model_context_window=<n>`; claude has no documented option, so the cap
  applies to Smithy's own display and compaction there.
- Security fix, container listener (`SMITHY_DAEMON_LISTEN_ALL=1`). `ContainerHandler` (server.go) exempted every OPTIONS from the daemon token, so a paired device's token got past the listener's check and reached the method-less routes (`/v1/servers/{name}/{rest...}`, `/v1/remote/tailnet`), which refused it only inside the handler. Now only a true CORS preflight from a `daemon.origins` origin (`answersPreflight`, origins.go; answered by `cors` before any route) passes without a token; every other request needs the daemon token, as on the other routes. The loopback listener is unchanged.
- `SMITHY_DAEMON_LISTEN_ALL=1` with a run that does not write `daemon.json` (`smithy --standalone`) now refuses to start with an error (main.go) instead of silently staying on loopback.
- The daemon no longer needs an agent CLI to start: chat, the API and the desktop app run without
  one. The autonomous loop (`smithy auto`) waits for an agent, shows `no agent` in its state, logs
  that once, and picks up an agent installed later without a restart. `smithy auto serve --once`
  still fails without one, since it has no loop to wait in.
- When the background daemon exits before it listens, the error now carries the daemon log's last
  line, not only the log's path.
- `smithy stop` signals the recorded daemon pid again when the daemon is hung (alive, but not answering `/v1/hello`). It signals only when the pid is alive, its `ps` command name contains `smithy` (basename, case-insensitive), and its start time matches `pid_start` when recorded; it sends SIGTERM, waits 5s, then SIGKILL only if it is still the same smithy process. A pid that fails the check (reused by another program) is never signaled, and a stale daemon.json is removed and reported. Trade-off: on Windows the process name is not read, so a hung daemon there still is not stopped, and a healthy daemon is identified by its hello answer instead.
- TK-241. A `daemon.json` left in a container volume after `docker rm -f` no longer makes the next container refuse to start with "already running". The daemon counts a recorded process as running only when it is alive and a smithy daemon answers `/v1/hello` at the recorded address; otherwise the file is stale and is removed before the start. A real running daemon still refuses a second start, and `smithy stop` only signals a process it can verify.
- The wait restarts after every message, turn or compaction. A running turn, a question waiting on
  you, or a conversation already compacted with nothing new since is never compacted.
- `install.sh` no longer asks server, client or both. `--server`, `--client` and `--both` are
  accepted and ignored. The daemon starts when bare `smithy` needs it; `smithy daemon install`
  stays a separate, optional service command.
- The installer no longer sets `client.local_daemon off`, which left a client install unable to chat
  without a saved server.
- Daemon event path (streamed replies and tool events): `BenchmarkLoad*` in `daemon/scale_test.go`, 64 sessions on an M-series Mac. A streamed text chunk drops from 6.9 us and 43 allocs to 2.2 us and 0 allocs (the reply's /btw tail is kept in a reused buffer and set under a per-session lock, not `sv.mu`, so chunks no longer wait behind store writes); a tool event drops from 103 to 19 allocs. Redact skips the secret rules a text cannot match (`work/proof`), with output unchanged. API and stored events are unchanged.
- Release builds add `ts_omit_*` tags for tailscale features the tailnet node does not use; the tags
  now live in `tools/scripts/release-tags.txt`, read by the release script and CI (ADR 0020
  amended). With the change below, the darwin/arm64 binary goes from 73.8 MB to 70.4 MB.
- The OpenAI and OpenRouter providers build only the Chat Completions or Responses service, not
  the full `openai.NewClient`, which linked every OpenAI service.
- `smithy-md --batch` renders across the CPUs, one glamour renderer per worker: opening a
  500-reply chat takes 47 ms instead of 120 ms (`BenchmarkChatMarkdown/open500`).
- `smithy doctor` starts `gh auth status` (a GitHub round trip) in the background while the
  local checks run.
- Tests: the chat tasks and stats panels and markdown settle use the `tick` hook, so no 2 s
  command wait (chat package 16 s to 6 s); `wait` shortens its first-poll retry delay; the new
  `testkit.Exe` writes each fake gh/git/agent script once, content-addressed, and hard-links it,
  since macOS scans every new executable on its first run (warden package 20 s to 5 s). The
  `/chill` status test no longer fails when the random verb is "stoking".
- `aiwire` is the protocol (one JSON call on stdin, events on stdout); `aihost` holds the SDK clients and is linked only by `cmd/smithy-ai`; `apiloop/provider.New` runs the helper (found beside smithy, `SMITHY_AI`, or PATH). ADR 0012 amended.
- Releases, `install.sh` and the checkout launcher build and install `smithy-ai` beside `smithy`.
- Regular expressions in the agent roles, roster, usage script and connect packages compile on first use (`internal/x/lazyre`), not at program start: `smithy --version` allocates 1.1 MB less at start (about 8.3 to 7.8 ms).
- `uninstall` checks daemon identity with `daemon.IdentifiedAsSmithy` (the rule `smithy stop` uses), again at the signal; tests cover an unrelated live process and a smithy-named one. Container listener comment corrected (`daemon/server.go`).
- CI: the changelog fragment check runs in its own `changelog` job. The `scope` job only routes, so the Go toolchain install no longer delays the go, web, skills and lint jobs.
- TK-242. Removed the old-version paths: the deprecated `daemon.idle_exit` setting and the `smithy daemon --idle-exit` flag (use `daemon.mode` and `daemon.linger`, or `--mode` and `--linger`). The TUI and web app no longer fall back for a daemon without `/v1/services`, and the web storage page no longer says a server is older. `smithy uninstall` no longer looks for the removed container sandbox networks; it still removes `smithy-*` images. A stale `auto.sandbox container` setting now gets the generic "not off or native" error.
- TK-242. The live channel no longer takes the token in the URL (`/v1/live?token=`). The daemon answers it 401, and the web app no longer falls back to it. The live channel takes a ticket from `POST /v1/live/ticket` (ADR 0022), or the `Authorization` header. A daemon from before v0.30 or a client that still sends `?token=` must be updated.
- On connect a client reads `GET /v1/hello` and compares major.minor.patch; a dev build on either
  side is not checked. Clients send `X-Smithy-Version`, and the daemon answers any other version
  with 426 Upgrade Required and both versions; `GET /v1/hello` stays open (TK-243).
- The one-click update: the page the daemon serves reloads (the daemon serves its own build). The
  desktop app installs its update through its updater and restarts when the daemon is newer. When
  the daemon on this machine is older, `POST /v1/update` runs `smithy update` and restarts the
  daemon on the new binary (service or background), and the page reloads once hello answers with
  its version. A daemon on another machine shows `smithy update` to run there.
- The TUI exits with the same message and the command: `smithy update` when the daemon is newer,
  `smithy stop, then smithy` when the daemon on this machine is older, `smithy update` on the server
  when a remote one is.
- Daemons before this release have no `POST /v1/update`: update them once by hand with
  `smithy update`. ADR 0024 amended: no supported version range.
