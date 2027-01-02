# Screens: where to see and do things

All of them show the same conversations, from the daemon on the computer where Smithy runs. Work goes on when a
window closes.

## Terminal

`smithy` opens the chat for the folder you are in and starts the daemon. `/` lists every command, `?` the keys.

| Key or command | |
|---|---|
| `tab`, `tab` again | the sessions, then the bots (`/sessions`, `/bots`) |
| `ctrl+k`, `ctrl+l` | search everything; agent and model |
| `/new`, `/projects` | a new session; change folder |
| `/decisions`, `/inbox` | what waits on you; what Smithy told you |
| `/artifacts`, `/config` | pages agents made; every setting |
| `/web`, `/detach` | the same in the browser; leave and keep the daemon |

## Web

`smithy web open` opens it, `smithy web` prints the link. The link signs that browser in, on this computer only; it stays
signed in until Settings > Devices > Sign out. "Not signed in" means: open it once more with `smithy web open`.

Home is where you write, and the button at its message box says to whom: a bot, several, or a coding session. The grid button
at the top right ("Everything else") opens every page; ⌘K or Ctrl+K searches them.

The microphone in the message box writes down what one says, on the computer where Smithy runs. No button there: Settings >
Voice says why (mostly a page without https, or no microphone). The same page picks what writes it down (Hex, TinyASR,
Whistle, BloodASR (beta), the Mac's own, or a server or program of one's own), says where the sound goes with each, tries it, and in the Mac app
turns on Talk to type in other apps: keys of one's own held, tapped or double tapped anywhere, and the words are typed where the
cursor is. When the keys do nothing there, that page says first what macOS does not allow, with a button.

| To see or do | Page |
|---|---|
| what each bot does, its conversations, a new bot | Bots `#/bots` |
| every conversation, also by status, such as failed | Sessions `#/sessions` |
| what waits for your answer | Decisions `#/decisions` |
| the pages agents made | Artifacts `#/artifacts` |
| what runs by itself | Automations `#/automations` |
| accounts in other apps; tools; skills | Apps `#/apps`, Tools `#/tools`, Skills `#/skills` |
| which agents are ready, install or sign in to one | Agents `#/agents` |
| cost and limits; what happened lately | Usage `#/usage`, Stats `#/stats` |
| everything else | Settings `#/settings`, with Keys, Channels, Devices, Notifications, Models, Doctor |

## Desktop app

The web in a window, with what a browser tab cannot do:
- It stays in the tray when you close the window and shows the system's own notification when work ends or fails or
  a decision waits.
- "Small window" (the tray menu, the menu at the top right, or Option+Shift+S) puts a small window over the other apps in
  place of the full one: who works, who needs you, the use of the 5 hours and the week, and today's cost. A press on a
  line opens that session; the same key goes back.
- It moves between this computer and saved servers from the menu at the top left.
- It carries Smithy: on a computer without it, "Use smithy on this computer" installs it, and "Connect to another computer"
  only connects. It updates itself (tray menu, Check for updates).

It is optional. Get it with `brew install --cask sthbryan/tap/smithy-desktop`, or from the release page on GitHub
(github.com/sthbryan/smithy): macOS on Apple silicon, Windows x64, Linux x64. The person's own terminal or browser does the same without it.

## Phone

Two ways, and they go together.

**A. The whole web, over Tailscale** (free, private to your devices):
1. Install Tailscale on the computer and on the phone, signed in with the same account.
2. On the computer: `smithy remote on`. It asks before it changes anything, and offers to let in your own Tailscale login:
   say yes, that is what signs the phone in. It also prints a code and a QR for `smithy join`: those are for another
   computer. The phone does not need them.
3. On the phone, open `https://<computer>.<tailnet>.ts.net` (`smithy remote status` prints it).
4. Add it to the Home Screen from the browser's share menu: it opens like an app, and on an iPhone only then can it
   notify you (Settings > Notifications > Notify this device).
5. The computer has to be on, and the daemon too. By default it stops some minutes after the last window
   closes: `smithy daemon install` keeps it on.

**B. A bot in Discord, Slack or Telegram**: write to it from the app you have. Nothing to open, no Tailscale:
`references/bots.md`, Connect a chat app.

`smithy remote on --cloudflare` does not serve a phone: it lets in only computers that paired with `smithy join`.

**On the phone**, the bar at the bottom has Home, Code, Decisions and Bots:
- what the bots are doing: **Bots**; what the coding sessions are doing: **Code**; what needs you: **Decisions**;
- the pages they made for you: the grid at the top right, then **Artifacts**. A link that starts with `http://127.0.0.1` opens
  only on the computer; from the Artifacts page, or tapped in a conversation of the web app, the same page opens on the phone.
- Keys and pairing work only on the computer where Smithy runs.

In a chat app you see that bot's threads, not the rest: ask it "what are the other sessions doing?" and it looks.

## Another computer

| To | Do |
|---|---|
| use this Smithy from another computer | `smithy remote on` here, then there the `smithy join …` line it prints (one use, 5 minutes) |
| the same over SSH | there: `smithy join ssh://me@box` |
| go back to the one here | `smithy servers use local`; `smithy servers` lists them |
| see or remove who has access | `smithy pair list`, `smithy pair revoke <name>`; or Settings > Devices |

## Install, update, remove

`smithy update --check` says whether there is a newer one, `smithy update` installs it. `smithy uninstall` lists what it would
remove and asks; bots, chats and keys stay without `--purge`. Each only when the person asks for it.
