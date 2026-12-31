---
name: about-smithy
description: "Use when a person asks about Smithy itself or wants something in it set up: what a part is for (terminal app, web, desktop app, phone, bots, sessions, routines, apps, artifacts, memory, board, workflows, settings), how to open it, make a bot, connect Discord, Slack or Telegram, write to several bots, give an agent a key, or why something failed. Not for work on a repo's code: that is use-smithy."
compatibility: "Needs the smithy binary (installed once by the user with the repo's install.sh)."
---

# about-smithy

Smithy runs the coding agents a person already has (their own CLIs, or models by API key) and gives them one place to
work: a program in the background, **the daemon**, holds every conversation, and each screen shows the same ones.
Answer from this skill and from the installed binary, not from memory: Smithy changes often.

`smithy <cmd>` for a command you run means `<skill-dir>/scripts/smithy <cmd>` (this file's folder); to the person, write plain
`smithy`. When a command here is refused, `smithy help <command>` is right and this text is old.

## Which screen

| | What it is for | Open it |
|---|---|---|
| Terminal app | a chat with any agent, in the folder you are in | `smithy` |
| Web | the same, plus pages to set things up: bots, channels, automations, apps, settings | `smithy web open` |
| Desktop app | the web in a window of its own: stays in the tray, tells you natively when something needs you, moves between computers, brings Smithy along | the app Smithy |
| Phone | the web in the phone's browser, over Tailscale; or a bot in Discord, Slack or Telegram. No app in a store | `smithy remote on` on the computer, then its `https://….ts.net` address |
| Command line | one thing at a time, scripts, and what you run for the person | `smithy help` |

Details, the phone step by step, other computers, updates: `references/screens.md`.

## The parts

- **Session**: a conversation with one coding agent in one folder. **Bot**: somebody to talk to with a job and
  instructions of its own, here or in a chat channel; it can build too. **Project**: a folder Smithy knows.
- **Decision**: a question that waits for the person. **Routine**: what a bot does by itself, on time or on an event.
  **Workflow**: a flow of steps you run. **Automations** is the page with both.
- **Artifact**: a page an agent made to look at. **Memory**: facts every agent shares. **Board**: tasks by status.
- **App**: a mail, calendar or other account agents may use. **Skill**: a text like this one. **Roster**: the models.

## What do they want?

| They ask | Do |
|---|---|
| make a bot, connect a chat app, ask several bots, a group of bots, a routine | `references/bots.md` |
| where do I see…, on my phone, on another computer, the desktop app | `references/screens.md` |
| a key for a service, an app, an artifact, memory, the board, a workflow, a model, a setting | `references/parts.md` |
| why did it fail, it does not answer, it is not there | `references/trouble.md` |
| set Smithy up for the first time | `smithy welcome` is theirs to run; for the skills' settings, **use-smithy** setup |

Work itself belongs to another skill; name it and use it if it is installed (`smithy skills --list`): code in a repo
**use-smithy**, which picks between **smelt** (build one thing), **warden** (many at once), **tend** (keep pull requests green),
**scout** (find out) and **ledger** (decisions and docs); a page to look at **pages**; no talk **hush**; shorter answers
**simple**; a clearer request `/refine`, which only the person starts.

## Rules

- **Look before you say.** `smithy status` (what runs), `smithy setup status` (what is missing), `smithy config get <key>`.
- **Answer with the exact step**: the command, or the page and the button. One way, the one that fits where they are;
  a second only when the first may not work for them. Say which steps are theirs and which you do.
- **Change only what they asked for**, then say what changed. A list in a setting is replaced whole: read it first and
  write it back with your entry added.
- **Theirs to do**: signing in to an agent or an app, making the bot in a chat app, typing a key. Never ask for a key in the
  chat. If they paste one, do not repeat or store it: they make a new one and type it where it belongs.
- **Theirs to decide**: who may reach Smithy or write to a bot, merging without asking, limits, uninstalling.
- **Are you inside Smithy?** Then you have its tools (`ask`, `artifact`, `config_get`…) and in a bot's conversation also
  `bot` and `routine`: prefer them to commands. An agent the person started elsewhere has none: use commands and files.
- Say it when Smithy cannot do something, and give the closest it can.
