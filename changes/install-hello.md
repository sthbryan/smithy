### Highlights

- The first time you open smithy it says what it is and how it works, and leaves you ready to write: a bot of your own, your name and how to talk to you, an agent installed and signed in, your project, and a chat app if you want one. Each step has a Skip, and there is one Skip all. The web app, the desktop app and the terminal walk the same steps.

### New

- Your first bot is yours: the welcome asks for its name and shows its face, which changes as you type and as often as you want. From then on it is who speaks, in the web app, the desktop app and the terminal. A new install no longer starts with two bots nobody chose; skip the step and there is one, `smithy`. An install from before keeps its bots, channels and routines as they were.
- "New bot" can start from a bot that comes with smithy: `ideas`, which turns loose ideas into issues, or `smithy`. The new one learns what they learn with each update.
- The main bot, who answers where a channel or a routine names none, can be any of yours: "Make it the main bot" in its page, or `smithy config set bots.main <name>`.
- The welcome shows the agents it found on your computer first, and then the ones you can add. With none it says that it needs at least one. It opens the browser to sign in to Claude Code or Codex, and sees on its own when you are done.
- smithy installs an agent with what you already use: mise, Homebrew, pnpm or npm, in that order, and its maker's script when there is none of them. It shows the exact command and lets you choose another way. Antigravity, Copilot, Cursor, Grok, Pi and Qwen Code install with a button too.
- "New folder", where you choose the folder of a project, makes one and adds it, in the web app and in the terminal (`n`). It starts with an empty first commit, so what an agent does in it shows from the first message.
- Settings, You opens the welcome again, and so does `smithy welcome`. Somebody who already has projects or sessions is asked their name at most.
- On another machine or in a container the welcome says where smithy runs, and not "this computer".

### Fixed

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

### Details

- New setting `bots.main` (your own settings only) and new key `like` in a bot's file. `GET /v1/bots` has `main` and `starts`, and is empty on a new install until its first bot is made; `welcome_steps` has `bot`.
- `GET /v1/setup` lists `ways` or `needs` for an agent that is missing, and `POST /v1/setup/agents/install` takes `with`. The catalog has `Mise`, `Brew` and `Builds`.
- `GET /v1/setup` has `welcome_steps` and `container`; `GET /v1/agents/{id}/login` says if a CLI is signed in, and `POST /v1/setup/agents/login` (daemon token only) runs the sign-in of a CLI that needs no terminal. The catalog has `SignedIn`, `Browser` and `Windows` for it.
- `POST /v1/projects` takes `{"in","new"}` to make a folder and add it, and its answer has `added`; `GET /v1/fs` has `wide`.
- Agent installs run with `pipefail` and no controlling terminal. A new install opens on the welcome and not on Settings.
- The terminal's welcome no longer walks the model, API keys and notifications: `/model`, `/keys` and `/config` have them.
